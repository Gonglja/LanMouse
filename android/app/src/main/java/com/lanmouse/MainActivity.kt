package com.lanmouse

import android.Manifest
import android.app.Activity
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageManager
import android.content.res.ColorStateList
import android.os.Build
import android.os.Bundle
import android.provider.Settings
import android.text.Editable
import android.text.TextWatcher
import android.view.View
import android.view.WindowInsets
import android.view.WindowManager
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputMethodManager
import android.widget.EditText
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView

class MainActivity : Activity() {
    private lateinit var scrollView: ScrollView
    private lateinit var hostField: EditText
    private lateinit var portField: EditText
    private lateinit var nameField: EditText
    private lateinit var hostError: TextView
    private lateinit var portError: TextView
    private lateinit var statusCard: LinearLayout
    private lateinit var statusDot: View
    private lateinit var statusTitle: TextView
    private lateinit var statusSubtitle: TextView
    private lateinit var connectButton: TextView
    private lateinit var resetButton: TextView
    private lateinit var accessibilityCard: LinearLayout
    private lateinit var accessibilityBadge: View
    private lateinit var accessibilityIcon: ImageView
    private lateinit var accessibilitySubtitle: TextView
    private lateinit var statusDetail: TextView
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
        window.setSoftInputMode(WindowManager.LayoutParams.SOFT_INPUT_ADJUST_RESIZE)
        setContentView(R.layout.activity_main)
        bindViews()
        if (Build.VERSION.SDK_INT >= 30) {
            window.setDecorFitsSystemWindows(false)
            scrollView.setOnApplyWindowInsetsListener { v, insets ->
                val bars = insets.getInsets(
                    WindowInsets.Type.systemBars() or WindowInsets.Type.ime()
                )
                v.setPadding(bars.left, bars.top, bars.right, bars.bottom)
                insets
            }
        }
        restorePrefs()
        bindListeners()
        if (Build.VERSION.SDK_INT >= 33 &&
            checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), 1)
        }
        render()
    }

    private fun bindViews() {
        scrollView = findViewById(R.id.scrollView)
        hostField = findViewById(R.id.hostField)
        portField = findViewById(R.id.portField)
        nameField = findViewById(R.id.nameField)
        hostError = findViewById(R.id.hostError)
        portError = findViewById(R.id.portError)
        statusCard = findViewById(R.id.statusCard)
        statusDot = findViewById(R.id.statusDot)
        statusTitle = findViewById(R.id.statusTitle)
        statusSubtitle = findViewById(R.id.statusSubtitle)
        connectButton = findViewById(R.id.connectButton)
        resetButton = findViewById(R.id.resetButton)
        accessibilityCard = findViewById(R.id.accessibilityCard)
        accessibilityBadge = findViewById(R.id.accessibilityBadge)
        accessibilityIcon = findViewById(R.id.accessibilityIcon)
        accessibilitySubtitle = findViewById(R.id.accessibilitySubtitle)
        statusDetail = findViewById(R.id.statusDetail)
    }

    private fun restorePrefs() {
        val prefs = getSharedPreferences("lanmouse", MODE_PRIVATE)
        hostField.setText(prefs.getString("host", ""))
        portField.setText(prefs.getString("port", "24800"))
        nameField.setText(prefs.getString("name", "Android"))
    }

    private fun bindListeners() {
        connectButton.setOnClickListener { onPrimaryClick() }
        resetButton.setOnClickListener { resetTrust() }
        accessibilityCard.setOnClickListener {
            startActivity(Intent(Settings.ACTION_ACCESSIBILITY_SETTINGS))
        }
        hostField.setOnEditorActionListener { _, actionId, _ ->
            if (actionId == EditorInfo.IME_ACTION_NEXT) {
                portField.requestFocus()
                true
            } else {
                false
            }
        }
        portField.setOnEditorActionListener { _, actionId, _ ->
            if (actionId == EditorInfo.IME_ACTION_NEXT) {
                nameField.requestFocus()
                true
            } else {
                false
            }
        }
        nameField.setOnEditorActionListener { _, actionId, _ ->
            if (actionId == EditorInfo.IME_ACTION_DONE) {
                hideKeyboard()
                true
            } else {
                false
            }
        }
        hostField.addTextChangedListener(clearErrorWatcher { hostError.visibility = View.GONE })
        portField.addTextChangedListener(clearErrorWatcher { portError.visibility = View.GONE })
    }

    private fun clearErrorWatcher(clear: () -> Unit) = object : TextWatcher {
        override fun beforeTextChanged(s: CharSequence?, start: Int, count: Int, after: Int) {}
        override fun onTextChanged(s: CharSequence?, start: Int, before: Int, count: Int) {}
        override fun afterTextChanged(s: Editable?) = clear()
    }

    private fun hideKeyboard() {
        val imm = getSystemService(Context.INPUT_METHOD_SERVICE) as InputMethodManager
        imm.hideSoftInputFromWindow(nameField.windowToken, 0)
    }

    private fun onPrimaryClick() {
        if (statusVisual(state).active) {
            stopSession()
            return
        }
        val errors = validateInput(hostField.text.toString(), portField.text.toString())
        showErrors(errors)
        if (errors.hasErrors) {
            if (errors.host != null) hostField.requestFocus() else portField.requestFocus()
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

    private fun showErrors(errors: InputErrors) {
        hostError.text = errors.host ?: ""
        hostError.visibility = if (errors.host != null) View.VISIBLE else View.GONE
        portError.text = errors.port ?: ""
        portError.visibility = if (errors.port != null) View.VISIBLE else View.GONE
    }

    private fun startSession() {
        val host = hostField.text.toString().trim()
        val portText = portField.text.toString().trim()
        val port = portText.toIntOrNull() ?: 24800
        val name = nameField.text.toString().trim().ifBlank { "Android" }
        getSharedPreferences("lanmouse", MODE_PRIVATE).edit()
            .putString("host", host)
            .putString("port", portText)
            .putString("name", nameField.text.toString())
            .apply()
        val i = Intent(this, ForegroundService::class.java).apply {
            action = ForegroundService.ACTION_START
            putExtra("host", host)
            putExtra("port", port)
            putExtra("name", name)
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

        statusCard.setBackgroundResource(statusBackground(visual.category))
        statusDot.backgroundTintList =
            ColorStateList.valueOf(getColor(dotColor(visual.category)))
        statusTitle.text = visual.title
        statusSubtitle.text = if (detail.isNotBlank()) detail else visual.defaultSubtitle

        connectButton.text = getString(
            if (visual.active) R.string.action_disconnect else R.string.action_connect
        )
        connectButton.setBackgroundResource(
            if (visual.active) R.drawable.bg_button_disconnect else R.drawable.bg_button_connect
        )
        connectButton.setTextColor(
            getColor(
                if (visual.active) R.color.button_disconnect_text else R.color.button_connect_text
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
