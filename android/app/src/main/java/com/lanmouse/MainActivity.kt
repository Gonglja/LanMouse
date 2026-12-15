package com.lanmouse

import android.Manifest
import android.app.Activity
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageManager
import android.os.Build
import android.os.Bundle
import android.provider.Settings
import android.text.InputType
import android.view.View
import android.view.WindowInsets
import android.view.WindowManager
import android.widget.Button
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView

class MainActivity : Activity() {
    private lateinit var hostField: EditText
    private lateinit var portField: EditText
    private lateinit var nameField: EditText
    private lateinit var statusView: TextView
    private lateinit var connectButton: Button
    private lateinit var resetButton: Button
    private lateinit var accessibilityButton: Button
    private var state = "stopped"
    private var detail = ""

    private val receiver = object : BroadcastReceiver() {
        override fun onReceive(context: Context?, intent: Intent?) {
            state = intent?.getStringExtra("state") ?: "stopped"
            detail = intent?.getStringExtra("detail") ?: ""
            render()
        }
    }

    private val activeStates = setOf("connecting", "connected", "reconnecting", "waiting_peer", "rejected")

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val prefs = getSharedPreferences("lanmouse", MODE_PRIVATE)
        val pad = dp(16)
        val root = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(pad, pad, pad, pad)
        }
        val scroll = ScrollView(this).apply {
            isFillViewport = true
            addView(root)
        }
        window.setSoftInputMode(WindowManager.LayoutParams.SOFT_INPUT_ADJUST_RESIZE)
        if (Build.VERSION.SDK_INT >= 30) {
            window.setDecorFitsSystemWindows(false)
            scroll.setOnApplyWindowInsetsListener { v, insets ->
                val bars = insets.getInsets(
                    WindowInsets.Type.systemBars() or WindowInsets.Type.ime()
                )
                v.setPadding(bars.left, bars.top, bars.right, bars.bottom)
                insets
            }
        }
        hostField = EditText(this).apply {
            hint = "PC IP"
            setText(prefs.getString("host", ""))
        }
        portField = EditText(this).apply {
            hint = "Port"
            inputType = InputType.TYPE_CLASS_NUMBER
            setText(prefs.getString("port", "24800"))
        }
        nameField = EditText(this).apply {
            hint = "Device name"
            setText(prefs.getString("name", "Android"))
        }
        connectButton = Button(this).apply {
            setOnClickListener {
                if (state in activeStates) stopSession() else startSession()
            }
        }
        resetButton = Button(this).apply {
            text = "重置信任"
            setOnClickListener {
                val i = Intent(this@MainActivity, ForegroundService::class.java).apply {
                    action = ForegroundService.ACTION_RESET_TRUST
                }
                startService(i)
                state = "stopped"
                detail = "trust reset"
                render()
            }
        }
        accessibilityButton = Button(this).apply {
            setOnClickListener {
                startActivity(Intent(Settings.ACTION_ACCESSIBILITY_SETTINGS))
            }
        }
        statusView = TextView(this).apply {
            setTextIsSelectable(true)
            setPadding(0, dp(12), 0, 0)
        }
        listOf(hostField, portField, nameField, connectButton, resetButton, accessibilityButton, statusView)
            .forEach { root.addView(it) }
        setContentView(scroll)
        if (Build.VERSION.SDK_INT >= 33 &&
            checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), 1)
        }
        render()
    }

    private fun startSession() {
        if (!MouseAccessibilityService.isEnabled(this)) {
            detail = "请先开启无障碍服务"
            render()
            return
        }
        val host = hostField.text.toString().trim()
        if (host.isEmpty()) {
            detail = "请输入 PC 地址"
            render()
            return
        }
        getSharedPreferences("lanmouse", MODE_PRIVATE).edit()
            .putString("host", host)
            .putString("port", portField.text.toString())
            .putString("name", nameField.text.toString())
            .apply()
        val i = Intent(this, ForegroundService::class.java).apply {
            action = ForegroundService.ACTION_START
            putExtra("host", host)
            putExtra("port", portField.text.toString().toIntOrNull() ?: 24800)
            putExtra("name", nameField.text.toString().ifBlank { "Android" })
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

    private fun render() {
        val enabled = MouseAccessibilityService.isEnabled(this)
        connectButton.isEnabled = enabled
        connectButton.text = if (state in activeStates) "断开" else "连接"
        resetButton.visibility = if (state == "fingerprint_changed") View.VISIBLE else View.GONE
        accessibilityButton.text = if (enabled) "无障碍服务已开启" else "开启无障碍服务"
        statusView.text = buildString {
            append("状态: ").append(state)
            if (detail.isNotBlank()) append("\n").append(detail)
        }
    }

    override fun onResume() {
        super.onResume()
        ClipboardBridge.setAppForeground(true)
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

    private fun dp(value: Int): Int = (value * resources.displayMetrics.density).toInt()

    override fun onStop() {
        super.onStop()
        unregisterReceiver(receiver)
    }
}
