package com.lanmouse

import android.Manifest
import android.app.Activity
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageManager
import android.content.res.ColorStateList
import android.graphics.Color
import android.os.Build
import android.os.Bundle
import android.provider.Settings
import android.view.View
import android.view.WindowInsets
import android.widget.FrameLayout
import android.widget.ImageButton
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView

class MainActivity : Activity() {
    private lateinit var root: FrameLayout
    private lateinit var scrollView: ScrollView
    private lateinit var settingsButton: ImageButton
    private lateinit var statusCard: LinearLayout
    private lateinit var statusDot: View
    private lateinit var statusTitle: TextView
    private lateinit var statusSubtitle: TextView
    private lateinit var protocolChip: TextView
    private lateinit var connectButton: TextView
    private lateinit var resetButton: TextView
    private lateinit var accessibilityCard: LinearLayout
    private lateinit var accessibilityBadge: View
    private lateinit var accessibilityIcon: ImageView
    private lateinit var accessibilitySubtitle: TextView
    private lateinit var statusDetail: TextView
    private var settings = AppSettings()
    private var state = "stopped"
    private var detail = ""
    private var accessibilityMessage: String? = null

    private val receiver = object : BroadcastReceiver() {
        override fun onReceive(context: Context?, intent: Intent?) {
            state = intent?.getStringExtra("state") ?: "stopped"
            detail = intent?.getStringExtra("detail") ?: ""
            render()
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContentView(R.layout.activity_main)
        bindViews()
        if (Build.VERSION.SDK_INT >= 30) {
            window.setDecorFitsSystemWindows(false)
            window.statusBarColor = Color.TRANSPARENT
            window.navigationBarColor = Color.TRANSPARENT
            if (Build.VERSION.SDK_INT >= 29) {
                window.isNavigationBarContrastEnforced = false
            }
            val density = resources.displayMetrics.density
            val baseMargin = (20 * density).toInt()
            root.setOnApplyWindowInsetsListener { _, insets ->
                val bars = insets.getInsets(WindowInsets.Type.systemBars())
                scrollView.setPadding(bars.left, bars.top, bars.right, bars.bottom)
                val lp = settingsButton.layoutParams as FrameLayout.LayoutParams
                lp.rightMargin = baseMargin + bars.right
                lp.bottomMargin = baseMargin + bars.bottom
                settingsButton.layoutParams = lp
                insets
            }
        }
        settings = loadSettings()
        bindListeners()
        if (Build.VERSION.SDK_INT >= 33 &&
            checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), 1)
        }
        render()
    }

    private fun bindViews() {
        root = findViewById(R.id.root)
        scrollView = findViewById(R.id.scrollView)
        settingsButton = findViewById(R.id.settingsButton)
        statusCard = findViewById(R.id.statusCard)
        statusDot = findViewById(R.id.statusDot)
        statusTitle = findViewById(R.id.statusTitle)
        statusSubtitle = findViewById(R.id.statusSubtitle)
        protocolChip = findViewById(R.id.protocolChip)
        connectButton = findViewById(R.id.connectButton)
        resetButton = findViewById(R.id.resetButton)
        accessibilityCard = findViewById(R.id.accessibilityCard)
        accessibilityBadge = findViewById(R.id.accessibilityBadge)
        accessibilityIcon = findViewById(R.id.accessibilityIcon)
        accessibilitySubtitle = findViewById(R.id.accessibilitySubtitle)
        statusDetail = findViewById(R.id.statusDetail)
    }

    private fun loadSettings(): AppSettings {
        val p = getSharedPreferences("lanmouse", MODE_PRIVATE)
        return AppSettings(
            host = p.getString("host", "") ?: "",
            port = p.getString("port", "24800") ?: "24800",
            name = p.getString("name", "Android") ?: "Android",
            quic = p.getBoolean("quic", true),
            clipboard = p.getBoolean("clipboard", true),
            invertX = p.getBoolean("invert_x", false),
            invertY = p.getBoolean("invert_y", false),
            scrollX = clampScrollScale(p.getFloat("scroll_x", 1f).toDouble()),
            scrollY = clampScrollScale(p.getFloat("scroll_y", 1f).toDouble()),
        )
    }

    private fun saveSettings(updated: AppSettings) {
        settings = updated
        getSharedPreferences("lanmouse", MODE_PRIVATE).edit()
            .putString("host", updated.host)
            .putString("port", updated.port)
            .putString("name", updated.name)
            .putBoolean("quic", updated.quic)
            .putBoolean("clipboard", updated.clipboard)
            .putBoolean("invert_x", updated.invertX)
            .putBoolean("invert_y", updated.invertY)
            .putFloat("scroll_x", updated.scrollX.toFloat())
            .putFloat("scroll_y", updated.scrollY.toFloat())
            .apply()
    }

    private fun bindListeners() {
        connectButton.setOnClickListener { onPrimaryClick() }
        resetButton.setOnClickListener { resetTrust() }
        settingsButton.setOnClickListener { openSettings() }
        accessibilityCard.setOnClickListener {
            startActivity(Intent(Settings.ACTION_ACCESSIBILITY_SETTINGS))
        }
    }

    private fun openSettings(initialErrors: InputErrors = InputErrors()) {
        SettingsSheet(
            activity = this,
            settings = settings,
            initialErrors = initialErrors,
            onSaved = { updated -> saveSettings(updated) },
            onResetTrust = { resetTrust() },
        ).show()
    }

    private fun onPrimaryClick() {
        if (statusVisual(state).active) {
            stopSession()
            return
        }
        val errors = validateInput(settings.host, settings.port)
        if (errors.hasErrors) {
            openSettings(errors)
            return
        }
        if (!MouseAccessibilityService.isEnabled(this)) {
            val message = getString(R.string.accessibility_required)
            accessibilityMessage = message
            detail = message
            render()
            scrollView.post { scrollView.smoothScrollTo(0, accessibilityCard.top) }
            return
        }
        startSession()
    }

    private fun startSession() {
        val host = settings.host
        val port = settings.port.toIntOrNull() ?: 24800
        val name = settings.name.ifBlank { "Android" }
        val i = Intent(this, ForegroundService::class.java).apply {
            action = ForegroundService.ACTION_START
            putExtra("host", host)
            putExtra("port", port)
            putExtra("name", name)
            putExtra("quic", settings.quic)
            putExtra("clipboard", settings.clipboard)
            putExtra("scroll_x", settings.scrollX)
            putExtra("scroll_y", settings.scrollY)
            putExtra("invert_x", settings.invertX)
            putExtra("invert_y", settings.invertY)
        }
        if (Build.VERSION.SDK_INT >= 26) startForegroundService(i) else startService(i)
    }

    private fun stopSession() {
        val i = Intent(this, ForegroundService::class.java).apply {
            action = ForegroundService.ACTION_STOP
        }
        startService(i)
        state = "stopped"
        detail = ""
        render()
    }

    private fun resetTrust() {
        val i = Intent(this, ForegroundService::class.java).apply {
            action = ForegroundService.ACTION_RESET_TRUST
        }
        startService(i)
        state = "stopped"
        detail = "trust reset"
        render()
    }

    private fun render() {
        val enabled = MouseAccessibilityService.isEnabled(this)
        val visual = statusVisual(state)

        val neutral = visual.category == VisualCategory.NEUTRAL
        statusCard.setBackgroundResource(statusBackground(visual.category))
        statusDot.backgroundTintList =
            ColorStateList.valueOf(getColor(dotColor(visual.category)))
        statusTitle.text = visual.title
        statusTitle.setTextColor(getColor(if (neutral) R.color.text_primary else R.color.on_state_primary))
        statusSubtitle.text = if (detail.isNotBlank()) detail else visual.defaultSubtitle
        statusSubtitle.setTextColor(getColor(if (neutral) R.color.text_secondary else R.color.on_state_secondary))
        protocolChip.setBackgroundResource(
            if (neutral) R.drawable.bg_chip_neutral else R.drawable.bg_chip
        )
        protocolChip.setTextColor(getColor(if (neutral) R.color.accent_text else R.color.on_state_primary))

        connectButton.text = getString(
            if (visual.active) R.string.action_disconnect else R.string.action_connect
        )
        connectButton.setBackgroundResource(
            when {
                visual.active -> R.drawable.bg_button_disconnect
                neutral -> R.drawable.bg_button_connect_accent
                else -> R.drawable.bg_button_connect
            }
        )
        connectButton.setTextColor(
            getColor(
                when {
                    visual.active -> R.color.button_disconnect_text
                    neutral -> R.color.on_state_primary
                    else -> R.color.button_connect_text
                }
            )
        )
        resetButton.visibility =
            if (state == "fingerprint_changed") View.VISIBLE else View.GONE

        if (enabled) {
            accessibilityMessage = null
            accessibilityBadge.backgroundTintList =
                ColorStateList.valueOf(getColor(R.color.accent_soft))
            accessibilityIcon.setImageResource(R.drawable.ic_check)
            accessibilityIcon.imageTintList =
                ColorStateList.valueOf(getColor(R.color.accent_text))
            accessibilitySubtitle.text = getString(R.string.accessibility_enabled)
            accessibilitySubtitle.setTextColor(getColor(R.color.accent_text))
        } else {
            val message = accessibilityMessage
            accessibilityBadge.backgroundTintList =
                ColorStateList.valueOf(getColor(R.color.warn_soft))
            accessibilityIcon.setImageResource(R.drawable.ic_alert)
            accessibilityIcon.imageTintList =
                ColorStateList.valueOf(getColor(if (message != null) R.color.danger else R.color.warn))
            accessibilitySubtitle.text = message ?: getString(R.string.accessibility_disabled)
            accessibilitySubtitle.setTextColor(
                getColor(if (message != null) R.color.danger else R.color.warn)
            )
        }

        statusDetail.text = buildString {
            append(getString(R.string.status_detail_format, state))
            if (detail.isNotBlank()) append(" · ").append(detail)
        }
    }

    private fun statusBackground(category: VisualCategory): Int = when (category) {
        VisualCategory.NEUTRAL -> R.drawable.bg_status_neutral
        VisualCategory.WARN -> R.drawable.bg_status_warn
        VisualCategory.OK -> R.drawable.bg_status_ok
        VisualCategory.DANGER -> R.drawable.bg_status_danger
    }

    private fun dotColor(category: VisualCategory): Int = when (category) {
        VisualCategory.NEUTRAL -> R.color.dot_neutral
        VisualCategory.WARN -> R.color.dot_warn
        VisualCategory.OK -> R.color.dot_ok
        VisualCategory.DANGER -> R.color.dot_danger
    }

    override fun onResume() {
        super.onResume()
        ClipboardBridge.setAppForeground(true)
        if (MouseAccessibilityService.isEnabled(this) &&
            detail == getString(R.string.accessibility_required)
        ) {
            detail = ""
        }
        render()
    }

    override fun onPause() {
        ClipboardBridge.setAppForeground(false)
        super.onPause()
    }

    override fun onStart() {
        super.onStart()
        val filter = IntentFilter(ForegroundService.ACTION_STATUS)
        if (Build.VERSION.SDK_INT >= 33) {
            registerReceiver(receiver, filter, Context.RECEIVER_NOT_EXPORTED)
        } else {
            registerReceiver(receiver, filter)
        }
        val (currentState, currentDetail) = ForegroundService.currentStatus()
        state = currentState
        detail = currentDetail
        render()
    }

    override fun onStop() {
        super.onStop()
        unregisterReceiver(receiver)
    }
}
