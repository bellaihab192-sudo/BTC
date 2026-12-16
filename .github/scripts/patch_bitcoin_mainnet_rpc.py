#!/usr/bin/env python3
"""Install QuickNode Bitcoin Mainnet broadcaster and wallet UI."""
from pathlib import Path
import shutil, sys
root = Path(sys.argv[1]).resolve()
repo = Path(__file__).resolve().parents[2]
src = repo / "internal" / "bitcoinrpc"
dst = root / "internal" / "bitcoinrpc"
for name in ("client.go", "client_test.go"):
    if not (src / name).is_file():
        raise SystemExit(f"missing Bitcoin RPC source: {name}")
dst.mkdir(parents=True, exist_ok=True)
for name in ("client.go", "client_test.go"):
    shutil.copy2(src / name, dst / name)
main = root / "cmd/node/main.go"
s = main.read_text()
imp = '\t"bitcoin-core-v3/internal/bridgejournal"'
if '"bitcoin-core-v3/internal/bitcoinrpc"' not in s:
    if imp not in s:
        raise SystemExit("Bitcoin RPC import anchor missing")
    s = s.replace(imp, imp + '\n\t"bitcoin-core-v3/internal/bitcoinrpc"', 1)
anchor = '\tmux.HandleFunc("/api/v1/amm/pools",'
handlers = r'''	// Bitcoin Mainnet gateway: only broadcasts transactions already signed by
	// an external Bitcoin wallet. It never handles private keys or debits this chain.
	mux.HandleFunc("/api/v1/bitcoin/mainnet/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet { http.Error(w, "GET required", http.StatusMethodNotAllowed); return }
		endpoint := os.Getenv("BITCOIN_RPC_URL")
		if endpoint == "" { endpoint = os.Getenv("QUICKNODE_BITCOIN_RPC_URL") }
		rpcToken := os.Getenv("BITCOIN_RPC_TOKEN")
		if rpcToken == "" { rpcToken = os.Getenv("QUICKNODE_BITCOIN_RPC_TOKEN") }
		if endpoint == "" { _ = json.NewEncoder(w).Encode(map[string]any{"configured": false, "chain": "unknown", "broadcast_enabled": false, "reason": "BITCOIN_RPC_URL is not configured"}); return }
		client, err := bitcoinrpc.NewWithToken(endpoint, rpcToken)
		if err != nil { http.Error(w, "Bitcoin RPC configuration is invalid", http.StatusServiceUnavailable); return }
		info, err := client.BlockchainInfo(r.Context())
		if err != nil { w.WriteHeader(http.StatusServiceUnavailable); _ = json.NewEncoder(w).Encode(map[string]any{"configured": true, "chain": "unknown", "broadcast_enabled": false, "reason": err.Error()}); return }
		_ = json.NewEncoder(w).Encode(map[string]any{"configured": true, "chain": info.Chain, "blocks": info.Blocks, "headers": info.Headers, "initial_block_download": info.InitialBlockDownload, "broadcast_enabled": info.Chain == "main" && !info.InitialBlockDownload})
	})
	mux.HandleFunc("/api/v1/bitcoin/mainnet/broadcast", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPost { http.Error(w, "POST required", http.StatusMethodNotAllowed); return }
		endpoint := os.Getenv("BITCOIN_RPC_URL")
		if endpoint == "" { endpoint = os.Getenv("QUICKNODE_BITCOIN_RPC_URL") }
		rpcToken := os.Getenv("BITCOIN_RPC_TOKEN")
		if rpcToken == "" { rpcToken = os.Getenv("QUICKNODE_BITCOIN_RPC_TOKEN") }
		if endpoint == "" { http.Error(w, "QuickNode Bitcoin Mainnet RPC is not configured", http.StatusServiceUnavailable); return }
		client, err := bitcoinrpc.NewWithToken(endpoint, rpcToken)
		if err != nil { http.Error(w, "Bitcoin RPC configuration is invalid", http.StatusServiceUnavailable); return }
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		dec := json.NewDecoder(r.Body); dec.DisallowUnknownFields()
		var body struct { RawTxHex string `json:"raw_tx_hex"` }
		if err := dec.Decode(&body); err != nil { http.Error(w, "invalid JSON body", http.StatusBadRequest); return }
		if strings.TrimSpace(body.RawTxHex) == "" { http.Error(w, "raw_tx_hex is required", http.StatusBadRequest); return }
		txid, info, err := client.BroadcastMainnet(r.Context(), body.RawTxHex)
		if err != nil { http.Error(w, err.Error(), http.StatusBadRequest); return }
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "broadcast_to_bitcoin_mainnet", "network": "bitcoin-mainnet", "txid": txid, "blocks": info.Blocks, "note": "This is a Bitcoin Mainnet transaction, separate from the native asset on this chain."})
	})
'''
# Refresh existing handlers as well as newly inserted ones. Older packaged
# archives may already contain the routes but still use the URL-only client.
s = s.replace(
    'endpoint := os.Getenv("QUICKNODE_BITCOIN_RPC_URL")',
    'endpoint := os.Getenv("BITCOIN_RPC_URL")\n\t\tif endpoint == "" { endpoint = os.Getenv("QUICKNODE_BITCOIN_RPC_URL") }\n\t\trpcToken := os.Getenv("BITCOIN_RPC_TOKEN")\n\t\tif rpcToken == "" { rpcToken = os.Getenv("QUICKNODE_BITCOIN_RPC_TOKEN") }'
)
s = s.replace('bitcoinrpc.New(endpoint)', 'bitcoinrpc.NewWithToken(endpoint, rpcToken)')
s = s.replace('QUICKNODE_BITCOIN_RPC_URL is not configured', 'BITCOIN_RPC_URL is not configured')

if '"/api/v1/bitcoin/mainnet/broadcast"' not in s:
    if anchor not in s:
        raise SystemExit("Bitcoin RPC handler insertion anchor missing")
    s = s.replace(anchor, handlers + anchor, 1)
# Only the read-only status endpoint is public. Keep POST broadcast behind
# the node's existing RPC authentication middleware; otherwise any caller
# could submit a signed transaction without authorization.
auth_anchor = '''\t\t\tif r.URL.Path == "/health" && r.Method == http.MethodGet {
\t\t\t\tmux.ServeHTTP(w, r)
\t\t\t\treturn
\t\t\t}
'''
auth_replacement = auth_anchor + '''\t\t\tif r.URL.Path == "/api/v1/bitcoin/mainnet/status" && r.Method == http.MethodGet {
\t\t\t\tmux.ServeHTTP(w, r)
\t\t\t\treturn
\t\t\t}
'''
if auth_anchor not in s:
    raise SystemExit("RPC auth middleware anchor missing; refusing to build an unauthenticated broadcast endpoint")
# Replace the historical exception that allowed both status and broadcast.
legacy_exemption = auth_anchor + '''\t\t\tif (r.URL.Path == "/api/v1/bitcoin/mainnet/status" && r.Method == http.MethodGet) ||
\t\t\t\t(r.URL.Path == "/api/v1/bitcoin/mainnet/broadcast" && r.Method == http.MethodPost) {
\t\t\t\tmux.ServeHTTP(w, r)
\t\t\t\treturn
\t\t\t}
'''
if legacy_exemption in s:
    s = s.replace(legacy_exemption, auth_replacement, 1)
elif '"/api/v1/bitcoin/mainnet/status" && r.Method == http.MethodGet' not in s:
    s = s.replace(auth_anchor, auth_replacement, 1)
if '"/api/v1/bitcoin/mainnet/broadcast" && r.Method == http.MethodPost' in s:
    raise SystemExit("broadcast authentication exemption remains; refusing to build")
main.write_text(s)

main.write_text(s)

wallet = root / "cmd/node/web/wallet.html"
if wallet.is_file():
    html = wallet.read_text()
    style_anchor = 'input{width:100%;'
    if 'textarea{width:100%;' not in html:
        if style_anchor not in html: raise SystemExit("wallet CSS insertion anchor missing")
        css = 'textarea{width:100%;min-height:110px;padding:13px;border-radius:11px;border:1px solid var(--line);background:#0c1425;color:white;margin:8px 0;font:12px ui-monospace,monospace}'
        html = html.replace(style_anchor, css + style_anchor, 1)
    card_anchor = '<div class="card"><h3>سجل المعاملات والتأكيدات</h3>'
    card = '''<div class="card"><h3>إرسال BTC على شبكة Bitcoin Mainnet عبر QuickNode</h3><p class="hint">هذا المسار يبث معاملة Bitcoin Mainnet موقّعة مسبقاً من محفظة Bitcoin خارجية. لا يرسل رصيد عملة شبكتنا ولا يستخدم مفاتيح محفظة الموقع.</p><div id="bitcoinMainnetState" class="status">جارٍ فحص اتصال QuickNode…</div><label>المعاملة الخام الموقّعة (Raw Transaction Hex)</label><textarea id="bitcoinRawTx" spellcheck="false" autocomplete="off" placeholder="الصق raw transaction hex الموقّع من محفظة Bitcoin"></textarea><button id="bitcoinBroadcast" class="btn secondary" disabled>بث المعاملة على Bitcoin Mainnet</button><p id="bitcoinBroadcastStatus" class="status"></p><button id="bitcoinStatusRefresh" class="btn secondary">فحص اتصال QuickNode</button></div>
'''
    if 'id="bitcoinRawTx"' not in html:
        if card_anchor not in html: raise SystemExit("wallet transaction-history anchor missing")
        html = html.replace(card_anchor, card + card_anchor, 1)
    js_anchor = "setInterval(()=>{if(keyPair)refreshMining()},5000);"
    js = '''async function refreshBitcoinMainnet(){const state=$('bitcoinMainnetState'),button=$('bitcoinBroadcast');try{const r=await fetch('/api/v1/bitcoin/mainnet/status',{cache:'no-store'}),d=await r.json();if(!r.ok)throw Error(d.reason||d.error||'تعذر فحص QuickNode');button.disabled=!d.broadcast_enabled;state.textContent=!d.configured?'QuickNode غير مهيأ على العقدة.':(d.chain==='main'?'متصل بشبكة Bitcoin Mainnet · ارتفاع '+d.blocks+' · بث المعاملات متاح':('الشبكة المتصلة ليست Bitcoin Mainnet: '+d.chain));}catch(e){button.disabled=true;state.textContent=e.message}}
$('bitcoinBroadcast').onclick=async()=>{const button=$('bitcoinBroadcast'),status=$('bitcoinBroadcastStatus');button.disabled=true;status.textContent='جارٍ التحقق من شبكة Bitcoin Mainnet وبث المعاملة…';try{const raw=$('bitcoinRawTx').value.trim();if(!/^(?:[0-9a-fA-F]{2})+$/.test(raw))throw Error('أدخل معاملة خام موقّعة بصيغة Hex صحيحة.');const r=await fetch('/api/v1/bitcoin/mainnet/broadcast',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({raw_tx_hex:raw})});const rawResponse=await r.text();let d;try{d=JSON.parse(rawResponse)}catch{d={error:rawResponse}}if(!r.ok)throw Error(d.error||'رفضت عقدة Bitcoin المعاملة');status.textContent='تم بث معاملة Bitcoin Mainnet. TXID: '+d.txid;$('bitcoinRawTx').value='';await refreshBitcoinMainnet()}catch(e){status.textContent='لم يتم البث: '+e.message;await refreshBitcoinMainnet()}finally{button.disabled=false;await refreshBitcoinMainnet()}};
$('bitcoinStatusRefresh').onclick=refreshBitcoinMainnet;refreshBitcoinMainnet();
'''
    if 'async function refreshBitcoinMainnet()' not in html:
        if js_anchor in html:
            html = html.replace(js_anchor, js + js_anchor, 1)
        else:
            # Current wallet UI has no mining interval; attach the controls
            # before the existing lock-handler assignment instead.
            js_anchor = "$('lock').onclick="
            if js_anchor not in html:
                raise SystemExit("wallet JavaScript insertion anchor missing")
            html = html.replace(js_anchor, js + js_anchor, 1)
    wallet.write_text(html)
