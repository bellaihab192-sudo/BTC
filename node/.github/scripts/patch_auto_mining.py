#!/usr/bin/env python3
from pathlib import Path
import sys

root = Path(sys.argv[1] if len(sys.argv) > 1 else ".")
main = root / "cmd/node/main.go"
wallet = root / "cmd/node/web/wallet.html"
s = main.read_text()
w = wallet.read_text()

if "/api/v1/mining/start" in s and 'id="startMining"' in w:
    w = w.replace("$('startMining').disabled=!!d.running;", "$('startMining').disabled=!!d.running||!d.genesis_reserve_ready;")
    w = w.replace("$('miningStatus').textContent=e.message;b.disabled=false}};", "$('miningStatus').textContent=e.message;await refreshMining()}};")
    wallet.write_text(w)
    print("automatic mining UI readiness state refreshed")
    raise SystemExit(0)

s = s.replace('import (\n\t"embed"', 'import (\n\t"context"\n\t"embed"')
s = s.replace('\t"strings"\n\t"sync"', '\t"strings"\n\t"sync"\n\t"time"')

old = '''\tmux.HandleFunc("/mine", func(w http.ResponseWriter, r *http.Request) {
\t\tif r.Method != "POST" {
\t\t\thttp.Error(w, "POST required", 405)
\t\t\treturn
\t\t}
\t\tmempoolMu.Lock()
\t\ttxs := make([]core.Transaction, 0, len(mempool))
\t\tfor _, tx := range mempool {
\t\t\ttxs = append(txs, tx)
\t\t}
\t\tmempoolMu.Unlock()
\t\tb, e := c.Mine(r.URL.Query().Get("address"), txs)
\t\tif e != nil {
\t\t\thttp.Error(w, e.Error(), 400)
\t\t\treturn
\t\t}
\t\tmempoolMu.Lock()
\t\tfor _, tx := range b.Transactions[1:] {
\t\t\tdelete(mempool, tx.ID)
\t\t}
\t\t_ = persistMempoolLocked(mempoolPath, mempool)
\t\tmempoolMu.Unlock()
\t\tsave()
\t\tnode.Broadcast()
\t\tjson.NewEncoder(w).Encode(b)
\t})
'''
new = '''\t// Automatic mining runs in the background after one explicit wallet action.
\t// Only the public payout address is sent; wallet private keys stay in-browser.
\tvar miningMu sync.Mutex
\tvar miningCancel context.CancelFunc
\tvar miningRunning bool
\tvar miningAddress string
\tvar miningBlocks uint64
\tvar miningLastError string

\tgenesisReserveReady := func() bool {
\t\tif len(c.Blocks) == 0 { return false }
\t\tfor _, tx := range c.Blocks[0].Transactions {
\t\t\tfor _, out := range tx.Outputs {
\t\t\t\tif out.Value == 500_000_000_000_000 && out.OutputAssetID() == core.AssetID &&
\t\t\t\t\tout.PoolID == "" && out.LPTokenPoolID == "" &&
\t\t\t\t\tstrings.HasPrefix(out.Address, core.AddressPrefix) && len(out.Address) == len(core.AddressPrefix)+64 {
\t\t\t\t\treturn true
\t\t\t\t}
\t\t\t}
\t\t}
\t\treturn false
\t}

\tminingStatus := func() map[string]any {
\t\tminingMu.Lock()
\t\tdefer miningMu.Unlock()
\t\tnode.Mu.Lock()
\t\theight := len(c.Blocks) - 1
\t\tnextReward := core.Reward(uint64(len(c.Blocks)))
\t\tnode.Mu.Unlock()
\t\treturn map[string]any{
\t\t\t"network_id": core.NetworkID, "running": miningRunning,
\t\t\t"address": miningAddress, "blocks_mined_this_session": miningBlocks,
\t\t\t"last_error": miningLastError, "height": height,
\t\t\t"next_reward_base_units": nextReward,
\t\t\t"genesis_reserve_ready": genesisReserveReady(),
\t\t}
\t}

\trunMiner := func(ctx context.Context, address string) {
\t\tdefer func() {
\t\t\tminingMu.Lock()
\t\t\tminingRunning = false
\t\t\tminingCancel = nil
\t\t\tminingMu.Unlock()
\t\t}()
\t\t// A one-second pacing interval protects the shared Railway CPU while
\t\t// keeping block production automatic and independent of browser requests.
\t\tpacer := time.NewTicker(time.Second)
\t\tdefer pacer.Stop()
\t\tfor {
\t\t\tselect { case <-ctx.Done(): return; default: }
\t\t\tmempoolMu.Lock()
\t\t\ttxs := make([]core.Transaction, 0, len(mempool))
\t\t\tfor _, tx := range mempool { txs = append(txs, tx) }
\t\t\tmempoolMu.Unlock()
\t\t\t// Serialize block creation with peer chain replacement.
\t\t\tnode.Mu.Lock()
\t\t\tb, err := c.Mine(address, txs)
\t\t\tnode.Mu.Unlock()
\t\t\tif err != nil {
\t\t\t\tminingMu.Lock()
\t\t\t\tminingLastError = err.Error()
\t\t\t\tminingMu.Unlock()
\t\t\t\treturn
\t\t\t}
\t\t\tmempoolMu.Lock()
\t\t\tfor _, tx := range b.Transactions[1:] { delete(mempool, tx.ID) }
\t\t\tif err := persistMempoolLocked(mempoolPath, mempool); err != nil { log.Printf("persist mempool after mining: %v", err) }
\t\t\tmempoolMu.Unlock()
\t\t\tsave()
\t\t\tnode.Broadcast()
\t\t\tminingMu.Lock()
\t\t\tminingBlocks++
\t\t\tminingLastError = ""
\t\t\tminingMu.Unlock()
\t\t\tlog.Printf("automatic mining: height=%d hash=%s payout=%s", b.Height, b.Hash, address)
\t\t\tselect { case <-ctx.Done(): return; case <-pacer.C: }
\t\t}
\t}

\tmux.HandleFunc("/api/v1/mining/status", func(w http.ResponseWriter, r *http.Request) {
\t\tw.Header().Set("Content-Type", "application/json")
\t\tw.Header().Set("Cache-Control", "no-store")
\t\tif r.Method != http.MethodGet { http.Error(w, "GET required", http.StatusMethodNotAllowed); return }
\t\t_ = json.NewEncoder(w).Encode(miningStatus())
\t})
\tmux.HandleFunc("/api/v1/mining/start", func(w http.ResponseWriter, r *http.Request) {
\t\tw.Header().Set("Content-Type", "application/json")
\t\tw.Header().Set("Cache-Control", "no-store")
\t\tif r.Method != http.MethodPost { http.Error(w, "POST required", http.StatusMethodNotAllowed); return }
\t\t// Do not mine until the 5M BTC reserve is part of canonical Genesis.
\t\tif !genesisReserveReady() {
\t\t\tw.WriteHeader(http.StatusServiceUnavailable)
\t\t\t\t_ = json.NewEncoder(w).Encode(map[string]string{"error":"mining is locked until the 5,000,000 BTC Genesis reserve is committed to consensus and verified"})
\t\t\treturn
\t\t}
\t\tvar req struct { Address string `json:"address"` }
\t\tif err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil { http.Error(w, "invalid JSON", http.StatusBadRequest); return }
\t\tif !strings.HasPrefix(req.Address, core.AddressPrefix) || len(req.Address) != len(core.AddressPrefix)+64 { http.Error(w, "invalid miner address", http.StatusBadRequest); return }
\t\tminingMu.Lock()
\t\tif miningRunning {
\t\t\tminingMu.Unlock()
\t\t\tw.WriteHeader(http.StatusConflict)
\t\t\t_ = json.NewEncoder(w).Encode(map[string]string{"error":"mining is already running"})
\t\t\treturn
\t\t}
\t\tctx, cancel := context.WithCancel(context.Background())
\t\tminingCancel, miningRunning, miningAddress, miningBlocks, miningLastError = cancel, true, req.Address, 0, ""
\t\tminingMu.Unlock()
\t\tgo runMiner(ctx, req.Address)
\t\t_ = json.NewEncoder(w).Encode(miningStatus())
\t})
\tmux.HandleFunc("/api/v1/mining/stop", func(w http.ResponseWriter, r *http.Request) {
\t\tw.Header().Set("Content-Type", "application/json")
\t\tw.Header().Set("Cache-Control", "no-store")
\t\tif r.Method != http.MethodPost { http.Error(w, "POST required", http.StatusMethodNotAllowed); return }
\t\tminingMu.Lock()
\t\tcancel := miningCancel
\t\tminingMu.Unlock()
\t\tif cancel != nil { cancel() }
\t\t_ = json.NewEncoder(w).Encode(map[string]any{"stopping": cancel != nil})
\t})
'''
if old not in s:
    raise SystemExit("could not find existing manual /mine route to replace")
s = s.replace(old, new, 1)

needle = '<div class="card"><h3>إرسال BTC</h3>'
mining = '''<div class="card" id="miningCard"><h3>تعدين BTC تلقائياً</h3><p class="hint">اضغط «بدء التعدين» مرة واحدة. ستواصل العقدة التعدين في الخلفية إلى عنوان محفظتك، ويمكنك إيقافه في أي وقت. لا يُرسل المفتاح الخاص إلى العقدة.</p><div class="assetrow"><span>حالة التعدين</span><b id="miningState">متوقف</b></div><div class="assetrow"><span>الكتل المنتجة في الجلسة</span><b id="minedBlocks">0</b></div><p id="miningStatus" class="status">جارٍ التحقق من حالة العقدة…</p><button id="startMining" class="btn">بدء التعدين</button> <button id="stopMining" class="btn secondary" disabled>إيقاف التعدين</button></div>
'''
if needle not in w:
    raise SystemExit("wallet mining card insertion point not found")
w = w.replace(needle, mining + needle, 1)
old_show = "function show(){ $('setup').classList.add('hidden');$('wallet').classList.remove('hidden');$('address').textContent=address;refresh() }"
new_show = "function show(){ $('setup').classList.add('hidden');$('wallet').classList.remove('hidden');$('address').textContent=address;refresh();refreshMining() }"
if old_show not in w:
    raise SystemExit("wallet show() insertion point not found")
w = w.replace(old_show, new_show, 1)
needle = "$('refresh').onclick=refresh;$('historyRefresh').onclick=loadHistory;"
js = '''async function refreshMining(){try{const r=await fetch('/api/v1/mining/status',{cache:'no-store'}),d=await r.json();if(!r.ok)throw Error(d.error||'تعذر قراءة حالة التعدين');$('miningState').textContent=d.running?'يعمل تلقائياً':'متوقف';$('minedBlocks').textContent=String(d.blocks_mined_this_session||0);$('startMining').disabled=!!d.running;$('stopMining').disabled=!d.running;$('miningStatus').textContent=d.last_error?'توقف بسبب خطأ: '+d.last_error:(!d.genesis_reserve_ready?'التعدين مقفل حتى تثبيت احتياطي Genesis البالغ 5 ملايين BTC.':'ارتفاع السلسلة: '+d.height+' · مكافأة الكتلة التالية: '+(d.next_reward_base_units/1e8).toFixed(8)+' BTC')}catch(e){$('miningStatus').textContent=e.message}}
$('startMining').onclick=async()=>{const b=$('startMining');b.disabled=true;$('miningStatus').textContent='جارٍ طلب بدء التعدين…';try{const r=await fetch('/api/v1/mining/start',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({address})});const d=await r.json();if(!r.ok)throw Error(d.error||'تعذر بدء التعدين');await refreshMining()}catch(e){$('miningStatus').textContent=e.message;b.disabled=false}};
$('stopMining').onclick=async()=>{const b=$('stopMining');b.disabled=true;try{const r=await fetch('/api/v1/mining/stop',{method:'POST'}),d=await r.json();if(!r.ok)throw Error(d.error||'تعذر إيقاف التعدين');$('miningStatus').textContent='جارٍ إيقاف عامل التعدين…';await refreshMining()}catch(e){$('miningStatus').textContent=e.message;b.disabled=false}};
setInterval(()=>{if(keyPair)refreshMining()},5000);
'''
if needle not in w:
    raise SystemExit("wallet mining JS insertion point not found")
w = w.replace(needle, js + needle, 1)

main.write_text(s)
wallet.write_text(w)
print("automatic mining worker, API and wallet controls patched")
