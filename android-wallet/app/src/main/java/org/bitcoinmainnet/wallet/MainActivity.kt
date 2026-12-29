package org.bitcoinmainnet.wallet

import android.app.Activity
import android.app.AlertDialog
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.view.View
import android.view.ViewGroup
import android.view.Gravity
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.RectF
import android.graphics.LinearGradient
import android.graphics.RadialGradient
import android.graphics.Shader
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.widget.Button
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import android.widget.Toast
import org.json.JSONArray
import java.util.concurrent.Executors
import java.net.HttpURLConnection
import java.net.URL

class MainActivity : Activity() {
    private val signer by lazy { AndroidKeystoreEd25519Signer() }
    private val importer by lazy { LegacyWalletImporter() }
    private val executor = Executors.newSingleThreadExecutor()
    private val mainHandler = Handler(Looper.getMainLooper())
    private var receiveAddress: String? = null
    private lateinit var status: TextView
    private lateinit var apiUrl: EditText
    private lateinit var accountApiUrl: EditText
    private lateinit var accountLoginButton: Button
    private lateinit var accountSessionReadout: TextView
    private var walletSessionClient: WalletSessionClient? = null
    private lateinit var walletReadout: TextView
    private lateinit var miningReadout: TextView
    private lateinit var miningRefreshButton: Button
    private lateinit var refreshButton: Button
    private lateinit var createWalletButton: Button
    private lateinit var importWalletButton: Button
    private lateinit var copyAddressButton: Button
    private lateinit var sendButton: Button
    private var walletUsesImportedKey: Boolean = false
    private var trackedTxid: String? = null
    private var trackedRecipient: String? = null
    private var confirmationPollInFlight = false
    private var activityResumed = false
    private val confirmationTracker = object : Runnable {
        override fun run() { pollTrackedTransaction() }
    }
    private val refreshTicker = object : Runnable {
        override fun run() {
            if (receiveAddress != null && refreshButton.isEnabled) refreshWallet()
            if (miningReadoutReady()) refreshMiningStatus()
            mainHandler.postDelayed(this, REFRESH_INTERVAL_MS)
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        window.statusBarColor = Color.rgb(7, 14, 29)
        window.navigationBarColor = Color.rgb(7, 14, 29)
        window.decorView.layoutDirection = View.LAYOUT_DIRECTION_RTL

        val scroll = ScrollView(this).apply {
            setBackgroundColor(Color.rgb(7, 14, 29))
            clipToPadding = false
            isFillViewport = true
        }
        val layout = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(dp(20), dp(22), dp(20), dp(36))
            layoutDirection = View.LAYOUT_DIRECTION_RTL
        }
        scroll.addView(layout, ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT)

        val hero = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setPadding(dp(18), dp(18), dp(18), dp(18))
            background = gradient(intArrayOf(Color.rgb(22, 43, 76), Color.rgb(10, 22, 43)), 26)
            elevation = dp(14).toFloat()
            rotationX = -2.2f
            cameraDistance = 12000f
        }
        val heroText = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL; layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f) }
        heroText.addView(label("BITCOIN MAINNET", 12f, Color.rgb(116, 190, 255), true))
        heroText.addView(label("محفظتك الرقمية", 25f, Color.WHITE, true).apply { setPadding(0, dp(5), 0, dp(5)) })
        heroText.addView(label("V31 · الشبكة الرئيسية", 13f, Color.rgb(176, 197, 224), false))
        hero.addView(heroText)
        hero.addView(android.widget.ImageView(this).apply {
            setImageResource(R.drawable.ic_launcher)
            scaleType = android.widget.ImageView.ScaleType.FIT_CENTER
            contentDescription = "Bitcoin Mainnet"
            setPadding(dp(5), dp(5), dp(5), dp(5))
        }, LinearLayout.LayoutParams(dp(112), dp(112)))
        layout.addView(hero, marginParams(bottom = 18))

        val networkPill = label("●  MAINNET · قراءة الرصيد والإرسال بعد التأكيد", 12f, Color.rgb(142, 220, 190), true).apply {
            setPadding(dp(12), dp(10), dp(12), dp(10))
            background = gradient(intArrayOf(Color.rgb(17, 55, 55), Color.rgb(14, 38, 49)), 18)
        }
        layout.addView(networkPill, marginParams(bottom = 14))

        val walletCard = panel()
        walletCard.addView(label("المحفظة", 18f, Color.WHITE, true))
        status = label("لم يتم إنشاء محفظة أو استيرادها بعد.", 14f, Color.rgb(197, 211, 232), false).apply { setPadding(0, dp(10), 0, dp(12)) }
        walletCard.addView(status)
        createWalletButton = actionButton("إنشاء محفظة آمنة")
        createWalletButton.setOnClickListener {
            if (importer.hasImportedWallet(this@MainActivity)) {
                status.text = "توجد محفظة مستوردة بالفعل. لن يتم إنشاء محفظة بديلة."
                return@setOnClickListener
            }
            createWalletButton.isEnabled = false
            status.text = "جارٍ إنشاء المحفظة وحماية المفتاح..."
            executor.execute {
                try {
                    val identity = signer.createOrLoadIdentity(this@MainActivity)
                    mainHandler.post {
                        if (!isFinishing && !isDestroyed) {
                            showIdentity(identity, status, copyAddressButton)
                            createWalletButton.isEnabled = true
                        }
                    }
                } catch (error: Exception) {
                    mainHandler.post {
                        if (!isFinishing && !isDestroyed) {
                            status.text = "تعذر إنشاء المحفظة: ${error.message ?: "مخزن مفاتيح Android غير مدعوم"}. التوقيع متوقف."
                            createWalletButton.isEnabled = true
                        }
                    }
                }
            }
        }
        walletCard.addView(createWalletButton, matchParams(bottom = 9))
        importWalletButton = actionButton("استيراد محفظة موجودة")
        importWalletButton.setOnClickListener {
            if (receiveAddress != null || signer.hasIdentity(this@MainActivity) || importer.hasImportedWallet(this@MainActivity)) {
                status.text = "توجد محفظة على هذا الجهاز. لن تتم الكتابة فوقها."
                return@setOnClickListener
            }
            val picker = Intent(Intent.ACTION_OPEN_DOCUMENT).apply {
                addCategory(Intent.CATEGORY_OPENABLE)
                type = "application/json"
            }
            startActivityForResult(picker, REQUEST_IMPORT_WALLET)
        }
        walletCard.addView(importWalletButton, matchParams(bottom = 9))
        copyAddressButton = actionButton("نسخ عنوان الاستقبال").apply {
            isEnabled = false
            setOnClickListener {
                val address = receiveAddress ?: return@setOnClickListener
                val clipboard = getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
                clipboard.setPrimaryClip(ClipData.newPlainText("Bitcoin Mainnet receive address", address))
                Toast.makeText(this@MainActivity, "تم نسخ عنوان الاستقبال", Toast.LENGTH_SHORT).show()
            }
        }
        walletCard.addView(copyAddressButton, matchParams(bottom = 9))
        sendButton = actionButton("إرسال BTC").apply {
            isEnabled = false
            setOnClickListener { showSendDialog() }
        }
        walletCard.addView(sendButton, matchParams())
        layout.addView(walletCard, marginParams(bottom = 16))

        val accountCard = panel()
        accountCard.addView(label("الحساب الرسمي وتسجيل الدخول الآمن", 18f, Color.WHITE, true))
        accountCard.addView(label("عنوان الموقع الرسمي الذي يستضيف واجهة الحساب (HTTPS). يتم توقيع تحدي الدخول محلياً بمفتاح محفظة V31.", 12f, Color.rgb(173, 192, 218), false).apply {
            setPadding(0, dp(8), 0, dp(6))
        })
        accountApiUrl = EditText(this).apply {
            setText("https://btc-official-web-mainnet.up.railway.app")
            hint = "https://official-site.example"
            setSingleLine(true)
            textSize = 13f
            setTextColor(Color.WHITE)
            setHintTextColor(Color.GRAY)
            setPadding(dp(12), dp(10), dp(12), dp(10))
            background = gradient(intArrayOf(Color.rgb(10, 20, 37), Color.rgb(15, 29, 49)), 12)
            inputType = android.text.InputType.TYPE_CLASS_TEXT or android.text.InputType.TYPE_TEXT_VARIATION_URI
            layoutDirection = View.LAYOUT_DIRECTION_LTR
        }
        accountCard.addView(accountApiUrl, matchParams(bottom = 10))
        accountLoginButton = actionButton("تسجيل الدخول بالمحفظة")
        accountLoginButton.isEnabled = false
        accountLoginButton.setOnClickListener { loginOfficialAccount() }
        accountCard.addView(accountLoginButton, matchParams(bottom = 10))
        accountSessionReadout = label("لم يتم إنشاء جلسة حساب بعد. تسجيل الدخول لا ينشئ معاملة ولا يفعّل السحب الخارجي.", 12f, Color.rgb(195, 211, 233), false).apply {
            setPadding(dp(12), dp(12), dp(12), dp(12))
            background = gradient(intArrayOf(Color.rgb(10, 19, 34), Color.rgb(13, 27, 45)), 14)
            textDirection = View.TEXT_DIRECTION_FIRST_STRONG
        }
        accountCard.addView(accountSessionReadout, matchParams(bottom = 10))
        accountCard.addView(actionButton("تحضير سحب إلى Bitcoin Core Mainnet").apply {
            setOnClickListener { showBitcoinMainnetWithdrawalDialog() }
        }, matchParams())
        layout.addView(accountCard, marginParams(bottom = 16))

        val features = panel()
        features.addView(label("مركز الأصول والخدمات", 18f, Color.WHITE, true))
        features.addView(label("هذه الأقسام ظاهرة لتوضيح خارطة التطبيق؛ الخدمات غير المتاحة ليست مفعّلة ولن تنفذ معاملات حالياً.", 12f, Color.rgb(165, 184, 210), false).apply { setPadding(0, dp(5), 0, dp(12)) })
        val featureGrid = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
        val row1 = LinearLayout(this).apply { orientation = LinearLayout.HORIZONTAL }
        row1.addView(featureTile("المعاملات", "السجل · غير مكتمل"), LinearLayout.LayoutParams(0, dp(92), 1f).apply { marginEnd = dp(7) })
        row1.addView(featureTile("التبديل", "Swap · غير مفعّل"), LinearLayout.LayoutParams(0, dp(92), 1f).apply { marginStart = dp(7) })
        val row2 = LinearLayout(this).apply { orientation = LinearLayout.HORIZONTAL }
        row2.addView(featureTile("التداول", "DEX / CEX · غير مفعّل"), LinearLayout.LayoutParams(0, dp(92), 1f).apply { marginEnd = dp(7) })
        row2.addView(featureTile("الشبكات", "BTC · EVM · BNB · قيد التطوير"), LinearLayout.LayoutParams(0, dp(92), 1f).apply { marginStart = dp(7) })
        val row3 = LinearLayout(this).apply { orientation = LinearLayout.HORIZONTAL }
        row3.addView(featureTile("Web3", "DApp · غير مفعّل"), LinearLayout.LayoutParams(0, dp(92), 1f).apply { marginEnd = dp(7) })
        row3.addView(featureTile("الأصول", "Tokens · غير مفعّل"), LinearLayout.LayoutParams(0, dp(92), 1f).apply { marginStart = dp(7) })
        val row4 = LinearLayout(this).apply { orientation = LinearLayout.HORIZONTAL }
        row4.addView(featureTile("التخزين Staking", "BTC · ETH · BNB · قيد التطوير"), LinearLayout.LayoutParams(0, dp(92), 1f))
        featureGrid.addView(row1)
        featureGrid.addView(row2, LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply { topMargin = dp(10) })
        featureGrid.addView(row3, LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply { topMargin = dp(10) })
        featureGrid.addView(row4, LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply { topMargin = dp(10) })
        features.addView(label("لا توجد عمليات Staking مفعّلة بعد. BTC على V31 شبكة إثبات عمل، ولن يظهر التخزين الأصلي إلا بعد اعتماد بروتوكول مخصص ومدقق. ETH وBNB يتطلبان برامج وعقوداً رسمية موثقة.", 11f, Color.rgb(255, 195, 112), false).apply { setPadding(0, dp(10), 0, 0) })
        features.addView(featureGrid)
        layout.addView(features, marginParams(bottom = 16))

        val nodeCard = panel()
        nodeCard.addView(label("اتصال شبكة Bitcoin Mainnet", 18f, Color.WHITE, true))
        nodeCard.addView(label("عنوان عقدة القراءة عبر HTTPS", 12f, Color.rgb(173, 192, 218), false).apply { setPadding(0, dp(10), 0, dp(5)) })
        apiUrl = EditText(this).apply {
            setText("https://btc-mainnet-v31-api.up.railway.app")
            hint = "https://node.example"
            setSingleLine(true)
            textSize = 13f
            setTextColor(Color.WHITE)
            setHintTextColor(Color.GRAY)
            setPadding(dp(12), dp(10), dp(12), dp(10))
            background = gradient(intArrayOf(Color.rgb(10, 20, 37), Color.rgb(15, 29, 49)), 12)
            inputType = android.text.InputType.TYPE_CLASS_TEXT or android.text.InputType.TYPE_TEXT_VARIATION_URI
            layoutDirection = View.LAYOUT_DIRECTION_LTR
        }
        nodeCard.addView(apiUrl, matchParams(bottom = 10))
        refreshButton = actionButton("تحديث الرصيد والمعاملات")
        refreshButton.isEnabled = false
        refreshButton.setOnClickListener { refreshWallet() }
        nodeCard.addView(refreshButton, matchParams(bottom = 10))
        walletReadout = label("لم يتم تحميل بيانات الشبكة بعد. أنشئ محفظة أو استوردها ثم حدّث البيانات.", 13f, Color.rgb(195, 211, 233), false).apply {
            setPadding(dp(12), dp(12), dp(12), dp(12))
            background = gradient(intArrayOf(Color.rgb(10, 19, 34), Color.rgb(13, 27, 45)), 14)
            textDirection = View.TEXT_DIRECTION_FIRST_STRONG
        }
        nodeCard.addView(walletReadout, matchParams())
        layout.addView(nodeCard, marginParams(bottom = 16))

        val miningCard = panel()
        miningCard.addView(label("⛏ تعدين Bitcoin Mainnet", 19f, Color.WHITE, true))
        miningCard.addView(label("متابعة عامل التعدين ومكافآت الكتل من عقدة V31 الرسمية.", 12f, Color.rgb(169, 190, 218), false).apply {
            setPadding(0, dp(6), 0, dp(10))
        })
        miningReadout = label("جارٍ قراءة حالة التعدين...", 13f, Color.rgb(202, 218, 239), false).apply {
            setPadding(dp(12), dp(12), dp(12), dp(12))
            background = gradient(intArrayOf(Color.rgb(10, 19, 34), Color.rgb(13, 27, 45)), 14)
        }
        miningCard.addView(miningReadout, matchParams(bottom = 10))
        miningRefreshButton = actionButton("تحديث حالة التعدين")
        miningRefreshButton.setOnClickListener { refreshMiningStatus() }
        miningCard.addView(miningRefreshButton, matchParams(bottom = 8))
        miningCard.addView(label("بدء التعدين وإيقافه من الهاتف غير متاحين بعد: العقدة تحمي أوامر التعدين بمفتاح RPC عام الصلاحيات. لن أضع هذا المفتاح داخل التطبيق. يلزم اعتماد صلاحية تعدين محدودة ومستقلة قبل تفعيل التحكم.", 11f, Color.rgb(255, 195, 112), false))
        layout.addView(miningCard, marginParams(bottom = 16))

        layout.addView(label("حماية الأصول أولاً", 14f, Color.rgb(255, 198, 116), true).apply {
            setPadding(dp(4), dp(6), dp(4), dp(4))
        })
        layout.addView(label("الإرسال يحدد المسار حسب العنوان: V31 المستقلة أو طلب سحب Bitcoin Core Mainnet عبر الحساب الرسمي. مسار Bitcoin Core متصل حالياً بعرض الرسوم وحجز الرصيد وUTXO فقط؛ التوقيع والبث الخارجي ما زالا مغلقين. لا تشارك ملف محفظتك أو عبارة الاسترداد أو كلمة المرور.", 12f, Color.rgb(143, 164, 193), false).apply {
            setPadding(dp(4), dp(4), dp(4), 0)
        })
        setContentView(scroll)
        // Resume confirmation tracking after an app restart; never resubmit the transaction.
        val savedTracking = getSharedPreferences("mainnet_tx_tracking", MODE_PRIVATE)
        trackedTxid = savedTracking.getString("txid", null)
        trackedRecipient = savedTracking.getString("recipient", null)
        if (trackedTxid != null && trackedRecipient != null) {
            sendButton.isEnabled = false
            status.text = "استئناف تتبع معاملة Mainnet السابقة دون إعادة إرسالها..."
            // Polling starts in onResume so backgrounded activities do not keep networking.
        }

        // Restore an existing public identity off the UI thread; never silently create a key.
        createWalletButton.isEnabled = false
        importWalletButton.isEnabled = false
        executor.execute {
            try {
                val deviceIdentity = if (signer.hasIdentity(this@MainActivity)) signer.loadIdentity(this@MainActivity) else null
                val importedIdentity = if (deviceIdentity == null && importer.hasImportedWallet(this)) {
                    importer.loadImportedIdentity(this)
                } else null
                mainHandler.post {
                    if (!isFinishing && !isDestroyed) {
                        when {
                            deviceIdentity != null -> {
                                showIdentity(deviceIdentity, status, copyAddressButton)
                                createWalletButton.isEnabled = false
                                importWalletButton.isEnabled = false
                            }
                            importedIdentity != null -> {
                                showImportedIdentity(importedIdentity, status, copyAddressButton)
                                createWalletButton.isEnabled = false
                                importWalletButton.isEnabled = false
                            }
                            else -> {
                                createWalletButton.isEnabled = true
                                importWalletButton.isEnabled = true
                            }
                        }
                    }
                }
            } catch (error: Exception) {
                mainHandler.post {
                    if (!isFinishing && !isDestroyed) {
                        status.text = "Existing wallet could not be loaded: ${error.message ?: "Keystore error"}. No replacement key was created."
                        createWalletButton.isEnabled = false
                        importWalletButton.isEnabled = false
                    }
                }
            }
        }
    }


    private fun dp(value: Int): Int = (value * resources.displayMetrics.density).toInt()

    private fun gradient(colors: IntArray, radius: Int): GradientDrawable =
        GradientDrawable(GradientDrawable.Orientation.TL_BR, colors).apply { cornerRadius = dp(radius).toFloat() }

    private fun panel(): LinearLayout = LinearLayout(this).apply {
        orientation = LinearLayout.VERTICAL
        setPadding(dp(16), dp(16), dp(16), dp(16))
        background = gradient(intArrayOf(Color.rgb(24, 39, 61), Color.rgb(13, 25, 43)), 22)
        elevation = dp(9).toFloat()
        rotationX = -1.2f
        cameraDistance = 14000f
    }

    private fun label(value: String, size: Float, color: Int, bold: Boolean): TextView =
        TextView(this).apply {
            text = value
            textSize = size
            setTextColor(color)
            typeface = if (bold) Typeface.create("sans-serif", Typeface.BOLD) else Typeface.create("sans-serif", Typeface.NORMAL)
            gravity = Gravity.START
        }

    private fun actionButton(value: String): Button = Button(this).apply {
        text = value
        textSize = 14f
        isAllCaps = false
        setTextColor(Color.WHITE)
        background = gradient(intArrayOf(Color.rgb(24, 117, 191), Color.rgb(15, 72, 132)), 14)
        elevation = dp(4).toFloat()
        stateListAnimator = null
        minHeight = dp(48)
    }

    private fun featureTile(title: String, detail: String): LinearLayout = LinearLayout(this).apply {
        orientation = LinearLayout.VERTICAL
        gravity = Gravity.CENTER_VERTICAL
        setPadding(dp(12), dp(10), dp(12), dp(10))
        background = gradient(intArrayOf(Color.rgb(28, 48, 73), Color.rgb(17, 32, 52)), 15)
        elevation = dp(4).toFloat()
        rotationX = -1.5f
        addView(label(title, 14f, Color.WHITE, true))
        addView(label(detail, 10f, Color.rgb(151, 179, 210), false).apply { setPadding(0, dp(5), 0, 0) })
    }

    private fun matchParams(bottom: Int = 0): LinearLayout.LayoutParams =
        LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply {
            if (bottom > 0) bottomMargin = dp(bottom)
        }

    private fun marginParams(bottom: Int = 0): LinearLayout.LayoutParams =
        LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply {
            if (bottom > 0) bottomMargin = dp(bottom)
        }

    private class ThreeDCoinView(context: Context) : View(context) {
        private val paint = Paint(Paint.ANTI_ALIAS_FLAG)
        private fun coinDp(value: Int): Float = value * resources.displayMetrics.density

        override fun onDraw(canvas: Canvas) {
            super.onDraw(canvas)
            val cx = width * 0.5f
            val cy = height * 0.5f
            val radius = minOf(width, height) * 0.39f
            // Extruded lower rim creates a visible coin thickness.
            paint.shader = LinearGradient(cx - radius, cy - radius, cx + radius, cy + radius,
                intArrayOf(Color.rgb(102, 62, 18), Color.rgb(255, 203, 91), Color.rgb(123, 70, 18)), null, Shader.TileMode.CLAMP)
            canvas.drawOval(RectF(cx - radius, cy - radius * 0.76f + coinDp(8), cx + radius, cy + radius * 0.76f + coinDp(8)), paint)
            // Main metallic face with radial highlights and a slight perspective ellipse.
            paint.shader = RadialGradient(cx - radius * 0.32f, cy - radius * 0.38f, radius * 1.45f,
                intArrayOf(Color.rgb(255, 231, 157), Color.rgb(237, 165, 55), Color.rgb(120, 66, 13)), null, Shader.TileMode.CLAMP)
            canvas.drawOval(RectF(cx - radius, cy - radius * 0.78f, cx + radius, cy + radius * 0.78f), paint)
            paint.shader = null
            paint.style = Paint.Style.STROKE
            paint.strokeWidth = coinDp(3).toFloat()
            paint.color = Color.rgb(255, 222, 133)
            canvas.drawOval(RectF(cx - radius * 0.82f, cy - radius * 0.64f, cx + radius * 0.82f, cy + radius * 0.64f), paint)
            paint.style = Paint.Style.FILL
            paint.color = Color.rgb(89, 48, 9)
            paint.typeface = Typeface.create("sans-serif", Typeface.BOLD)
            paint.textSize = radius * 1.12f
            val mark = "₿"
            paint.getTextBounds(mark, 0, mark.length, android.graphics.Rect())
            canvas.drawText(mark, cx - paint.measureText(mark) / 2f, cy + radius * 0.35f, paint)
            paint.color = Color.argb(90, 255, 255, 255)
            paint.strokeWidth = coinDp(2).toFloat()
            paint.style = Paint.Style.STROKE
            canvas.drawArc(RectF(cx - radius * 0.72f, cy - radius * 0.55f, cx + radius * 0.72f, cy + radius * 0.55f), 205f, 105f, false, paint)
            paint.style = Paint.Style.FILL
            paint.shader = null
        }
    }

    @Deprecated("Use Activity Result APIs when migrating the minimum Android dependency set")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        super.onActivityResult(requestCode, resultCode, data)
        if (requestCode != REQUEST_IMPORT_WALLET || resultCode != RESULT_OK) return
        val uri: Uri = data?.data ?: run {
            Toast.makeText(this, "No wallet file selected", Toast.LENGTH_SHORT).show()
            return
        }
        val passwordInput = EditText(this).apply {
            hint = "كلمة مرور النسخة الاحتياطية (اتركها فارغة لملف JSON القديم)"
            inputType = android.text.InputType.TYPE_CLASS_TEXT or android.text.InputType.TYPE_TEXT_VARIATION_PASSWORD
            setSingleLine(true)
        }
        AlertDialog.Builder(this)
            .setTitle("استيراد محفظة Bitcoin Mainnet")
            .setMessage("إذا كان الملف صادراً من الموقع الرسمي، أدخل كلمة المرور التي استخدمتها عند تصديره. تتم عملية فك التشفير محلياً على هذا الجهاز.")
            .setView(passwordInput)
            .setNegativeButton("إلغاء", null)
            .setPositiveButton("استيراد") { _, _ ->
                val backupPassword = passwordInput.text?.toString()?.toCharArray() ?: CharArray(0)
                status.text = "جارٍ التحقق من ملف المحفظة وفك تشفيره محلياً..."
                importWalletButton.isEnabled = false
                executor.execute {
                    try {
                        val identity = importer.importLegacy(
                            uri, contentResolver, this, signer.hasIdentity(this@MainActivity), backupPassword
                        )
                        mainHandler.post {
                            if (!isFinishing && !isDestroyed) {
                                showImportedIdentity(identity, status, copyAddressButton)
                                createWalletButton.isEnabled = false
                                importWalletButton.isEnabled = false
                                status.append("\nتم تشفير المفتاح محلياً باستخدام Android Keystore. لم يتم رفع أي بيانات سرية.")
                            }
                        }
                    } catch (error: Exception) {
                        mainHandler.post {
                            if (!isFinishing && !isDestroyed) {
                                status.text = "رُفض استيراد المحفظة: ${error.message ?: "فشل التحقق أو فك التشفير"}. لم يتم استبدال أي محفظة موجودة."
                                importWalletButton.isEnabled = true
                            }
                        }
                    } finally {
                        backupPassword.fill('\u0000')
                    }
                }
            }
            .show()
    }

    private fun showImportedIdentity(
        identity: LegacyWalletImporter.ImportedIdentity,
        status: TextView,
        copyAddress: Button
    ) {
        receiveAddress = identity.address
        walletUsesImportedKey = true
        copyAddress.isEnabled = true
        sendButton.isEnabled = true
        refreshButton.isEnabled = true
        accountLoginButton.isEnabled = true
        status.text = "Existing V31 wallet imported and encrypted on this device.\nReceive address:\n${identity.address}\n\nPublic key:\n${identity.publicKeyHex}\n\nPrivate key remains encrypted locally. Sending requires a final review and explicit confirmation."
    }

    override fun onResume() {
        super.onResume()
        activityResumed = true
        mainHandler.removeCallbacks(refreshTicker)
        mainHandler.postDelayed(refreshTicker, REFRESH_INTERVAL_MS)
        if (trackedTxid != null) {
            mainHandler.removeCallbacks(confirmationTracker)
            mainHandler.post(confirmationTracker)
        }
    }

    override fun onPause() {
        activityResumed = false
        mainHandler.removeCallbacks(refreshTicker)
        mainHandler.removeCallbacks(confirmationTracker)
        super.onPause()
    }


    private fun miningReadoutReady(): Boolean = ::miningReadout.isInitialized

    private fun refreshMiningStatus() {
        if (!::miningReadout.isInitialized) return
        val base = apiUrl.text.toString().trim().trimEnd('/')
        if (!base.startsWith("https://")) {
            miningReadout.text = "يلزم عنوان عقدة HTTPS صالح لقراءة حالة التعدين."
            return
        }
        miningRefreshButton.isEnabled = false
        miningReadout.text = "جارٍ جلب حالة التعدين من Bitcoin Mainnet..."
        executor.execute {
            var connection: HttpURLConnection? = null
            try {
                connection = (URL("$base/api/v1/mining/status").openConnection() as HttpURLConnection).apply {
                    requestMethod = "GET"
                    connectTimeout = 8_000
                    readTimeout = 8_000
                    setRequestProperty("Accept", "application/json")
                    setRequestProperty("Cache-Control", "no-store")
                }
                val code = connection.responseCode
                val stream = if (code in 200..299) connection.inputStream else connection.errorStream
                val body = stream.bufferedReader(Charsets.UTF_8).use { it.readText().take(16_384) }
                if (code !in 200..299) throw IllegalStateException("HTTP $code: ${body.take(300)}")
                val data = org.json.JSONObject(body)
                val running = data.optBoolean("running")
                val ready = data.optBoolean("genesis_reserve_ready")
                val blocks = data.optLong("blocks_mined_this_session")
                val height = data.optLong("height")
                val reward = data.optLong("next_reward_base_units")
                val address = data.optString("address", "")
                val error = data.optString("last_error", "")
                val report = buildString {
                    append(if (running) "الحالة: عامل التعدين يعمل على العقدة\n" else "الحالة: عامل التعدين متوقف\n")
                    append("ارتفاع السلسلة: $height\n")
                    append("كتل مستخرجة في الجلسة الحالية: $blocks\n")
                    append("مكافأة الكتلة التالية: ${btc(reward)} BTC\n")
                    append("عنوان استلام مكافأة التعدين: ${if (address.isBlank() || address == "null") "غير محدد" else address}\n")
                    append("جاهزية احتياطي Genesis: ${if (ready) "مؤكد من العقدة" else "غير متحقق — التعدين مقفل"}")
                    if (error.isNotBlank() && error != "null") append("\nآخر خطأ: $error")
                    if (!ready) append("\nلم يتم السماح بالتعدين لأن شرط احتياطي Genesis لم يثبت.")
                }
                mainHandler.post {
                    if (!isFinishing && !isDestroyed) {
                        miningReadout.text = report
                        miningRefreshButton.isEnabled = true
                    }
                }
            } catch (error: Exception) {
                mainHandler.post {
                    if (!isFinishing && !isDestroyed) {
                        miningReadout.text = "تعذر التحقق من التعدين: ${error.message ?: "خطأ اتصال"}. لا يتم افتراض أن التعدين يعمل."
                        miningRefreshButton.isEnabled = true
                    }
                }
            } finally {
                connection?.disconnect()
            }
        }
    }

    private fun loginOfficialAccount() {
        val address = receiveAddress ?: run {
            accountSessionReadout.text = "أنشئ محفظة V31 أو استوردها أولاً."
            return
        }
        val base = accountApiUrl.text.toString().trim().trimEnd('/')
        accountLoginButton.isEnabled = false
        accountSessionReadout.text = "جارٍ التحقق من أصل HTTPS وتوقيع تحدي تسجيل الدخول محلياً..."
        executor.execute {
            try {
                val publicKey = if (walletUsesImportedKey) {
                    importer.loadImportedIdentity(this@MainActivity).publicKeyHex
                } else {
                    signer.loadIdentity(this@MainActivity).publicKeyHex
                }
                val client = WalletSessionClient(base, signLoginMessage = { message ->
                    if (walletUsesImportedKey) {
                        importer.signImportedV31Preimage(this@MainActivity, message)
                    } else {
                        signer.signV31Preimage(this@MainActivity, message)
                    }
                })
                val login = client.login(address, publicKey)
                val current = client.currentUser().optJSONObject("user")
                    ?: throw IllegalStateException("Authenticated session could not be read back")
                mainHandler.post {
                    if (!isFinishing && !isDestroyed) {
                        walletSessionClient = client
                        accountSessionReadout.text = "تم تسجيل الدخول والتحقق من الجلسة.\n" +
                            "طريقة الدخول: ${login.optString("loginMethod")}\n" +
                            "معرّف الحساب: ${current.optString("id")}\n" +
                            "نوع الحساب: ${if (current.optString("email").endsWith("@wallet.invalid")) "حساب محفظة فقط" else "مرتبط بالحساب"}\n" +
                            "الجلسة محفوظة كـ HttpOnly Secure cookie داخل العميل.\n" +
                            "لم يتم إنشاء سحب أو حجز UTXO أو توقيع أو بث معاملة."
                        accountLoginButton.isEnabled = true
                    }
                }
            } catch (error: Exception) {
                mainHandler.post {
                    if (!isFinishing && !isDestroyed) {
                        walletSessionClient = null
                        accountSessionReadout.text = "فشل تسجيل الدخول: ${error.message ?: "تعذر الاتصال بواجهة الحساب"}. لم يتم إرسال أي معاملة."
                        accountLoginButton.isEnabled = true
                    }
                }
            }
        }
    }
    /**
     * Connects the authenticated Android account session to the existing
     * server-approved Bitcoin Mainnet withdrawal quote and atomic reservation.
     * Signing/broadcast are intentionally not exposed until the custody worker
     * has an audited signer, broadcaster, and settlement/finality adapter.
     */
    private fun showBitcoinMainnetWithdrawalDialog(prefillDestination: String? = null, prefillAmountSats: String? = null) {
        val session = walletSessionClient
        if (session == null) {
            accountSessionReadout.text = "سجّل الدخول بالمحفظة إلى الحساب الرسمي أولاً."
            return
        }
        val requestIdInput = EditText(this).apply {
            hint = "UUID لطلب موافق عليه (اتركه فارغاً لإنشاء طلب جديد)"
            setSingleLine(true)
            textSize = 13f
            layoutDirection = View.LAYOUT_DIRECTION_LTR
        }
        val destinationInput = EditText(this).apply {
            hint = "عنوان Bitcoin Core Mainnet (1… / 3… / bc1…)"
            setSingleLine(true)
            textSize = 13f
            layoutDirection = View.LAYOUT_DIRECTION_LTR
            if (!prefillDestination.isNullOrBlank()) setText(prefillDestination)
        }
        val amountInput = EditText(this).apply {
            hint = "المبلغ بالساتوشي"
            setSingleLine(true)
            textSize = 13f
            inputType = android.text.InputType.TYPE_CLASS_NUMBER
            layoutDirection = View.LAYOUT_DIRECTION_LTR
            if (!prefillAmountSats.isNullOrBlank()) setText(prefillAmountSats)
        }
        val form = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(dp(20), dp(8), dp(20), 0)
            addView(requestIdInput, matchParams(bottom = 10))
            addView(destinationInput, matchParams(bottom = 10))
            addView(amountInput, matchParams())
        }
        val dialog = AlertDialog.Builder(this)
            .setTitle("سحب Bitcoin Core Mainnet")
            .setMessage("أدخل عنوان Bitcoin Mainnet والمبلغ. اترك UUID فارغاً لإنشاء طلب سحب جديد؛ سيحتاج الطلب إلى مراجعة وموافقة قبل عرض الرسوم والحجز. أو أدخل UUID لطلب موافق عليه لمتابعة عرضه. لا يتم التوقيع أو البث هنا.")
            .setView(form)
            .setNegativeButton("إلغاء", null)
            .setPositiveButton("جلب عرض الرسوم", null)
            .create()
        dialog.setOnShowListener {
            dialog.getButton(AlertDialog.BUTTON_POSITIVE).setOnClickListener {
                val requestId = requestIdInput.text.toString().trim()
                val destination = destinationInput.text.toString().trim()
                val amountSats = amountInput.text.toString().trim()
                if ((!requestId.isBlank() && !WalletSessionClient.UUID_PATTERN.matches(requestId)) ||
                    !MainnetDestinationValidator.validate(MainnetDestinationValidator.Network.BITCOIN_CORE, destination) ||
                    !amountSats.matches(Regex("^[1-9][0-9]{0,14}$"))) {
                    accountSessionReadout.text = "تحقق من UUID الاختياري وعنوان Bitcoin Mainnet والمبلغ الصحيح بالساتوشي. لم يُنشأ حجز."
                    return@setOnClickListener
                }
                dialog.getButton(AlertDialog.BUTTON_POSITIVE).isEnabled = false
                accountSessionReadout.text = "جارٍ التحقق من الطلب الموافق عليه وجلب عرض الرسوم من خدمة Bitcoin Mainnet..."
                executor.execute {
                    try {
                        if (requestId.isBlank()) {
                            val created = session.createBitcoinMainnetWithdrawalRequest(destination, amountSats)
                            mainHandler.post {
                                if (isFinishing || isDestroyed) return@post
                                dialog.dismiss()
                                val createdId = created.optString("requestId")
                                accountSessionReadout.text =
                                    "تم إنشاء طلب سحب Bitcoin Mainnet. الحالة: ${created.optString("status")}\n" +
                                    "رقم الطلب: $createdId\n" +
                                    "يلزم اعتماد الطلب وتحديد رسوم الشبكة قبل متابعة عرض الرسوم والحجز. لم يتم خصم الرصيد أو حجز UTXO أو توقيع أو بث أي معاملة."
                                AlertDialog.Builder(this@MainActivity)
                                    .setTitle("طلب السحب قيد المراجعة")
                                    .setMessage("رقم الطلب:\n$createdId\n\nاحتفظ بهذا الرقم. بعد اعتماد الطلب وتثبيت رسومه، أدخله في شاشة السحب لمتابعة عرض الرسوم وحجز UTXO.")
                                    .setPositiveButton("حسناً", null)
                                    .show()
                            }
                            return@execute
                        }
                        val quote = session.quoteBitcoinMainnetWithdrawal(requestId, destination, amountSats)
                        mainHandler.post {
                            if (isFinishing || isDestroyed) return@post
                            dialog.dismiss()
                            val outpoints = quote.optJSONArray("selectedOutpoints") ?: JSONArray()
                            val details = buildString {
                                append("الشبكة: Bitcoin Core Mainnet\n")
                                append("الوجهة: $destination\n")
                                append("المبلغ: $amountSats sat\n")
                                append("رسوم الشبكة: ${quote.optString("feeSats")} sat\n")
                                append("معدل الرسوم: ${quote.optString("feeRateSatVbyte")} sat/vB\n")
                                append("حجم المعاملة التقديري: ${quote.optInt("estimatedVbytes")} vB\n")
                                append("عدد UTXO المختارة: ${outpoints.length()}\n")
                                append("إجمالي المدخلات: ${quote.optString("totalInputSats")} sat\n")
                                append("انتهاء العرض: ${quote.optString("quoteExpiresAt")}\n\n")
                                append("سيحجز التأكيد رصيد المستخدم ومخرجات الاحتياطي فقط. لا يوجد توقيع أو بث في هذه المرحلة.")
                            }
                            val review = AlertDialog.Builder(this@MainActivity)
                                .setTitle("مراجعة عرض السحب")
                                .setMessage(details)
                                .setNegativeButton("إلغاء", null)
                                .setPositiveButton("تأكيد حجز الرصيد وUTXO", null)
                                .create()
                            review.setOnShowListener {
                                review.getButton(AlertDialog.BUTTON_POSITIVE).setOnClickListener {
                                    review.getButton(AlertDialog.BUTTON_POSITIVE).isEnabled = false
                                    accountSessionReadout.text = "جارٍ إعادة التحقق من UTXO وحجز رصيد الحساب ذرياً..."
                                    executor.execute {
                                        try {
                                            val reserved = session.reserveBitcoinMainnetWithdrawal(quote)
                                            mainHandler.post {
                                                if (isFinishing || isDestroyed) return@post
                                                review.dismiss()
                                                accountSessionReadout.text =
                                                    "تم تأكيد الحجز في خدمة السحب.\n" +
                                                    "طلب السحب: ${reserved.optString("requestId")}\n" +
                                                    "معرّف العرض: ${reserved.optString("quoteId")}\n" +
                                                    "عدد UTXO المحجوزة: ${reserved.optInt("outpointCount")}\n" +
                                                    "الحالة: ${reserved.optString("reserved")}\n\n" +
                                                    "التوقيع والبث الخارجي ما زالا متوقفين حتى اكتمال موصل الحفظ والتوقيع والتسوية واختبارهما. لم تُرسل معاملة Bitcoin إلى الشبكة."
                                            }
                                        } catch (error: Exception) {
                                            mainHandler.post {
                                                if (!isFinishing && !isDestroyed) {
                                                    accountSessionReadout.text = "فشل حجز السحب: ${error.message ?: "تعذر إتمام الحجز"}. لم يتم توقيع أو بث معاملة."
                                                    review.getButton(AlertDialog.BUTTON_POSITIVE).isEnabled = true
                                                }
                                            }
                                        }
                                    }
                                }
                            }
                            review.show()
                        }
                    } catch (error: Exception) {
                        mainHandler.post {
                            if (!isFinishing && !isDestroyed) {
                                accountSessionReadout.text = "تعذر إنشاء عرض السحب: ${error.message ?: "الطلب غير متاح أو غير موافق عليه"}. لم يتم حجز رصيد أو بث معاملة."
                                dialog.getButton(AlertDialog.BUTTON_POSITIVE).isEnabled = true
                            }
                        }
                    }
                }
            }
        }
        dialog.show()
    }

    private fun showSendDialog() {
        val recipientInput = EditText(this).apply {
            hint = "عنوان المستلم على الشبكة المحددة"
            setSingleLine(true)
            textSize = 14f
            layoutDirection = View.LAYOUT_DIRECTION_LTR
        }
        val amountInput = EditText(this).apply {
            hint = "المبلغ بـ BTC (حتى 8 منازل عشرية)"
            setSingleLine(true)
            textSize = 14f
            inputType = android.text.InputType.TYPE_CLASS_NUMBER or android.text.InputType.TYPE_NUMBER_FLAG_DECIMAL
            layoutDirection = View.LAYOUT_DIRECTION_LTR
        }
        val form = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(dp(20), dp(8), dp(20), 0)
            addView(recipientInput, matchParams(bottom = 12))
            addView(amountInput, matchParams())
        }
        AlertDialog.Builder(this)
            .setTitle("إرسال BTC — اختيار الشبكة تلقائياً")
            .setMessage("سيُحدد التطبيق المسار من صيغة العنوان: V31 المستقلة أو Bitcoin Core Mainnet. لا تشارك مفاتيحك. يتطلب سحب Bitcoin Core طلباً موافقاً عليه في الحساب الرسمي.")
            .setView(form)
            .setNegativeButton("إلغاء", null)
            .setPositiveButton("مراجعة المعاملة") { _, _ ->
                prepareSendReview(recipientInput.text.toString().trim(), amountInput.text.toString().trim())
            }
            .show()
    }

    private fun prepareSendReview(recipient: String, amount: String) {
        // Route Bitcoin Core destinations into the authenticated external-withdrawal
        // workflow. Never pass an external address to the independent V31 transaction API.
        if (MainnetDestinationValidator.validate(MainnetDestinationValidator.Network.BITCOIN_CORE, recipient)) {
            try {
                val sats = java.math.BigDecimal(amount).movePointRight(8).longValueExact()
                require(sats > 0L && sats <= 2_100_000_000_000_000L) {
                    "المبلغ خارج نطاق Bitcoin Mainnet"
                }
                showBitcoinMainnetWithdrawalDialog(recipient, sats.toString())
            } catch (error: Exception) {
                status.text = "المبلغ غير صالح: أدخل BTC حتى 8 منازل عشرية. لم يتم إنشاء طلب أو بث معاملة."
                sendButton.isEnabled = true
            }
            return
        }
        if (!MainnetDestinationValidator.validate(MainnetDestinationValidator.Network.V31_BTC, recipient)) {
            status.text = "العنوان ليس عنوان V31 أو Bitcoin Core Mainnet صالحاً. لم تُنشأ معاملة ولم يُبث شيء."
            sendButton.isEnabled = true
            return
        }
        val sender = receiveAddress ?: return
        sendButton.isEnabled = false
        status.text = "جارٍ تجهيز المعاملة محلياً والتحقق من المدخلات القابلة للإنفاق..."
        executor.execute {
            try {
                val base = apiUrl.text.toString().trim()
                val snapshot = MainnetReadOnlyApi(base).readWallet(sender)
                val imported = walletUsesImportedKey
                val publicKey = if (imported) {
                    importer.loadImportedIdentity(this@MainActivity).publicKeyHex
                } else {
                    signer.loadIdentity(this@MainActivity).publicKeyHex
                }
                val client = V31TransactionClient(base) { preimage ->
                    if (imported) importer.signImportedV31Preimage(this@MainActivity, preimage)
                    else signer.signV31Preimage(this@MainActivity, preimage)
                }
                // V31 currently has no mandatory fee schedule: show zero explicitly, never invent one.
                val review = client.build(snapshot.balance, sender, publicKey, recipient, amount, 0L)
                mainHandler.post {
                    if (isFinishing || isDestroyed) return@post
                    val details = "الشبكة: V31 Mainnet (مستقلة عن Bitcoin Core)\n" +
                        "من: $sender\n" +
                        "إلى: ${review.recipient}\n" +
                        "المبلغ: ${btc(review.amountSatoshi)} BTC\n" +
                        "الرسوم: ${btc(review.feeSatoshi)} BTC\n" +
                        "الباقي: ${btc(review.changeSatoshi)} BTC\n" +
                        "إجمالي المدخلات: ${btc(review.inputSatoshi)} BTC\n" +
                        "معرّف المعاملة: سيُحسب بعد التأكيد والتوقيع المحلي\n\n" +
                        "تحقق من العنوان والمبلغ. الضغط على «تأكيد وإرسال» سيبث المعاملة إلى Mainnet."
                    AlertDialog.Builder(this@MainActivity)
                        .setTitle("مراجعة نهائية قبل الإرسال")
                        .setMessage(details)
                        .setNegativeButton("إلغاء") { _, _ -> sendButton.isEnabled = true }
                        .setPositiveButton("تأكيد وإرسال") { _, _ -> submitReviewedTransaction(client, review) }
                        .setOnCancelListener { sendButton.isEnabled = true }
                        .show()
                }
            } catch (error: Exception) {
                mainHandler.post {
                    if (!isFinishing && !isDestroyed) {
                        status.text = "تعذر تجهيز المعاملة: ${error.message ?: "خطأ تحقق"}. لم يتم إرسال أي شيء."
                        sendButton.isEnabled = true
                    }
                }
            }
        }
    }

    private fun submitReviewedTransaction(client: V31TransactionClient, review: V31TransactionClient.Review) {
        sendButton.isEnabled = false
        status.text = "تم التأكيد. جارٍ توقيع معاملة V31 محلياً ثم إرسالها إلى عقدة V31..."
        executor.execute {
            try {
                val signedReview = client.sign(review)
                val result = client.submit(signedReview)
                mainHandler.post {
                    if (!isFinishing && !isDestroyed) {
                        trackedTxid = result.txid
                        trackedRecipient = review.recipient
                        getSharedPreferences("mainnet_tx_tracking", MODE_PRIVATE).edit()
                            .putString("txid", result.txid).putString("recipient", review.recipient).apply()
                        status.text = "قبلت العقدة المعاملة محلياً، وهذا ليس تأكيداً نهائياً.\nTXID: ${result.txid}\nإقرارات الأقران: ${result.peersAccepted}/${result.peersAttempted}\nجارٍ تتبع التأكيدات وتحديث بيانات المستلم..."
                        sendButton.isEnabled = false
                        refreshWallet()
                        mainHandler.removeCallbacks(confirmationTracker)
                        if (activityResumed) mainHandler.post(confirmationTracker)
                    }
                }
            } catch (error: Exception) {
                mainHandler.post {
                    if (!isFinishing && !isDestroyed) {
                        status.text = "لم يتأكد قبول المعاملة: ${error.message ?: "انقطاع اتصال"}. لا تعاود الإرسال تلقائياً؛ حدّث السجل أولاً للتحقق."
                        sendButton.isEnabled = true
                        refreshWallet()
                    }
                }
            }
        }
    }

    private fun pollTrackedTransaction() {
        val txid = trackedTxid ?: return
        val recipient = trackedRecipient ?: return
        if (confirmationPollInFlight) return
        confirmationPollInFlight = true
        val base = apiUrl.text.toString().trim().trimEnd('/')
        executor.execute {
            try {
                val connection = (URL("$base/api/v1/tx?txid=$txid").openConnection() as HttpURLConnection).apply {
                    requestMethod = "GET"
                    connectTimeout = 8_000
                    readTimeout = 10_000
                    setRequestProperty("Accept", "application/json")
                    setRequestProperty("Cache-Control", "no-store")
                }
                val txData = try {
                    val code = connection.responseCode
                    val stream = if (code in 200..299) connection.inputStream else connection.errorStream
                    val body = stream?.bufferedReader(Charsets.UTF_8)?.use { it.readText().take(65_536) }.orEmpty()
                    if (code !in 200..299) throw IllegalStateException("TX lookup HTTP $code: $body")
                    org.json.JSONObject(body)
                } finally { connection.disconnect() }
                val recipientSnapshot = MainnetReadOnlyApi(base).readWallet(recipient)
                val txStatus = txData.optString("status", "unknown")
                val height = recipientSnapshot.balance.optLong("height", -1L)
                val blockHeight = txData.optLong("height", -1L)
                val confirmations = if (txStatus == "confirmed" && blockHeight >= 0L && height >= blockHeight) height - blockHeight + 1L else 0L
                val projected = recipientSnapshot.balance.optLong("projected_balance_satoshi")
                val confirmed = recipientSnapshot.balance.optLong("confirmed_balance_satoshi")
                val report = when {
                    txStatus == "pending" -> "المعاملة قيد الانتظار (0/6 تأكيدات).\nTXID: $txid\nرصيد المستلم المتوقع: ${btc(projected)} BTC\nتحديث تلقائي مستمر."
                    txStatus == "confirmed" && confirmations < FINAL_CONFIRMATIONS -> "المعاملة ضمن كتلة Mainnet.\nالتأكيدات: $confirmations/$FINAL_CONFIRMATIONS\nTXID: $txid\nرصيد المستلم المؤكد: ${btc(confirmed)} BTC\nالرصيد المتوقع: ${btc(projected)} BTC"
                    txStatus == "confirmed" -> "بلغت المعاملة عتبة التأكيد المعتمدة (6 تأكيدات أو أكثر).\nTXID: $txid\nرصيد المستلم المؤكد: ${btc(confirmed)} BTC\nتم تحديث قراءة محفظة المستلم من العقدة."
                    else -> "حالة المعاملة غير معروفة حالياً؛ سيستمر التحقق دون إعادة إرسالها.\nTXID: $txid"
                }
                mainHandler.post {
                    confirmationPollInFlight = false
                    if (!isFinishing && !isDestroyed && trackedTxid == txid) {
                        status.text = report
                        if (txStatus == "confirmed" && confirmations >= FINAL_CONFIRMATIONS) {
                            trackedTxid = null
                            trackedRecipient = null
                            getSharedPreferences("mainnet_tx_tracking", MODE_PRIVATE).edit().clear().apply()
                            sendButton.isEnabled = true
                            mainHandler.removeCallbacks(confirmationTracker)
                        } else if (activityResumed) mainHandler.postDelayed(confirmationTracker, CONFIRMATION_POLL_INTERVAL_MS)
                    }
                }
            } catch (error: Exception) {
                mainHandler.post {
                    confirmationPollInFlight = false
                    if (!isFinishing && !isDestroyed && trackedTxid == txid) {
                        status.text = "تعذر تحديث حالة التأكيد مؤقتاً؛ لم تتم إعادة الإرسال.\nTXID: $txid\n${error.message ?: "انقطاع اتصال"}\nستُعاد المحاولة تلقائياً."
                        if (activityResumed) mainHandler.postDelayed(confirmationTracker, CONFIRMATION_POLL_INTERVAL_MS)
                    }
                }
            }
        }
    }

    private fun refreshWallet() {
        val address = receiveAddress ?: return
        val url = apiUrl.text.toString().trim()
        refreshButton.isEnabled = false
        walletReadout.text = "Reading V31 Mainnet…"
        executor.execute {
            try {
                val snapshot = MainnetReadOnlyApi(url).readWallet(address)
                val balance = snapshot.balance
                val confirmed = balance.optLong("confirmed_balance_satoshi")
                val projected = balance.optLong("projected_balance_satoshi", confirmed)
                val unconfirmed = projected - confirmed
                val utxos = balance.optJSONArray("utxos") ?: JSONArray()
                val spendable = balance.optLong("spendable_balance_satoshi")
                val pendingReceived = balance.optLong("pending_received_satoshi")
                val pendingSpent = balance.optLong("pending_spent_satoshi")
                val transactions = snapshot.history.optJSONArray("transactions") ?: JSONArray()
                val height = balance.optLong("height")
                val report = buildString {
                    append("Verified network: ${snapshot.identity.optString("chain_id")}\n")
                    append("Confirmed: ${btc(confirmed)} BTC\n")
                    append("Unconfirmed net change: ${btc(unconfirmed)} BTC\n")
                    append("Projected total: ${btc(projected)} BTC\n")
                    append("Pending received: ${btc(pendingReceived)} BTC\n")
                    append("Pending spent: ${btc(pendingSpent)} BTC\n")
                    append("Spendable (node-reported): ${btc(spendable)} BTC\n")
                    append("UTXOs: ${utxos.length()} (full node-reported set)\n")
                    for (i in 0 until minOf(utxos.length(), 8)) {
                        val item = utxos.optJSONObject(i) ?: continue
                        val outpoint = item.optJSONObject("outpoint")
                        val output = item.optJSONObject("output")
                        append("  • ${outpoint?.optString("txid")?.take(12)}…:${outpoint?.optInt("index")} ")
                        append("${btc(output?.optLong("value") ?: 0L)} BTC")
                        if (item.optBoolean("coinbase")) append(" (coinbase, height ${item.optLong("height")})")
                        append("\n")
                    }
                    append("Transactions in history: ${transactions.length()}\n")
                    for (i in 0 until minOf(transactions.length(), 8)) {
                        val tx = transactions.optJSONObject(i) ?: continue
                        val txid = tx.optString("txid", "transaction")
                        append("  • ${txid.take(16)}… ${tx.optString("status", "recorded")}")
                        val confirmations = tx.optLong("confirmations")
                        if (confirmations > 0) append(" ($confirmations conf.)")
                        append("\n")
                        append("    Sent ${btc(tx.optLong("sent_satoshi"))} BTC · ")
                        append("Received ${btc(tx.optLong("received_satoshi"))} BTC · ")
                        append("Fee ${btc(tx.optLong("fee_satoshi"))} BTC\n")
                    }
                    append("Mainnet height: $height\n")
                    append("\nتم تحديث بيانات محفظة Bitcoin Mainnet V31.")
                }
                mainHandler.post {
                    walletReadout.text = report
                    refreshButton.isEnabled = true
                }
            } catch (error: Exception) {
                mainHandler.post {
                    walletReadout.text = "Mainnet read failed: ${error.message ?: "connection error"}. No balance is being assumed."
                    refreshButton.isEnabled = true
                }
            }
        }
    }

    private fun btc(satoshi: Long): String = String.format(java.util.Locale.US, "%.8f", satoshi / 100_000_000.0)

    private companion object {
        const val REFRESH_INTERVAL_MS = 30_000L
        const val CONFIRMATION_POLL_INTERVAL_MS = 15_000L
        const val FINAL_CONFIRMATIONS = 6L
        const val REQUEST_IMPORT_WALLET = 3101
    }

    private fun showIdentity(
        identity: AndroidKeystoreEd25519Signer.Identity,
        status: TextView,
        copyAddress: Button
    ) {
        receiveAddress = identity.address
        walletUsesImportedKey = false
        copyAddress.isEnabled = true
        sendButton.isEnabled = true
        refreshButton.isEnabled = true
        accountLoginButton.isEnabled = true
        status.text = "Wallet key available in Android Keystore.\nReceive address:\n${identity.address}\n\nPublic key:\n${identity.publicKeyHex}\n\nRecovery export is not implemented. Do not uninstall the app or reset this device if you need this key."
    }

    override fun onDestroy() {
        activityResumed = false
        mainHandler.removeCallbacks(refreshTicker)
        mainHandler.removeCallbacks(confirmationTracker)
        executor.shutdownNow()
        super.onDestroy()
    }
}
