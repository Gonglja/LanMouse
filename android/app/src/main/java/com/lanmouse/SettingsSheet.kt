package com.lanmouse

import android.app.Activity
import android.app.AlertDialog
import android.app.Dialog
import android.content.Context
import android.graphics.Bitmap
import android.graphics.Color
import android.graphics.drawable.BitmapDrawable
import android.graphics.drawable.ColorDrawable
import android.graphics.drawable.LayerDrawable
import android.os.Build
import android.text.Editable
import android.text.TextWatcher
import android.view.Gravity
import android.view.KeyEvent
import android.view.View
import android.view.Window
import android.view.WindowInsets
import android.view.WindowManager
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputMethodManager
import android.widget.EditText
import android.widget.ScrollView
import android.widget.Switch
import android.widget.TextView

class SettingsSheet(
    private val activity: Activity,
    private val settings: AppSettings,
    private val initialErrors: InputErrors,
    private val onSaved: (AppSettings) -> Unit,
    private val onResetTrust: () -> Unit,
) {
    private lateinit var dialog: Dialog
    private var blurredBackground: Bitmap? = null
    private lateinit var root: View
    private lateinit var sheetScroll: ScrollView
    private lateinit var hostField: EditText
    private lateinit var portField: EditText
    private lateinit var nameField: EditText
    private lateinit var hostError: TextView
    private lateinit var portError: TextView
    private lateinit var quicSwitch: Switch
    private lateinit var clipboardSwitch: Switch
    private lateinit var invertYSwitch: Switch
    private lateinit var invertXSwitch: Switch
    private lateinit var scrollYField: EditText
    private lateinit var scrollXField: EditText
    private lateinit var scrollYError: TextView
    private lateinit var scrollXError: TextView

    fun show() {
        dialog = Dialog(activity, R.style.Theme_LanMouse_Sheet)
        dialog.setContentView(R.layout.sheet_settings)
        dialog.setCanceledOnTouchOutside(false)
        bindViews()
        restoreValues()
        bindListeners()
        dialog.setOnDismissListener {
            blurredBackground?.recycle()
            blurredBackground = null
        }
        dialog.show()
        val window = dialog.window
        if (window != null) {
            window.setLayout(
                WindowManager.LayoutParams.MATCH_PARENT,
                WindowManager.LayoutParams.MATCH_PARENT
            )
            window.setGravity(Gravity.BOTTOM)
            window.setSoftInputMode(WindowManager.LayoutParams.SOFT_INPUT_ADJUST_RESIZE)
            if (Build.VERSION.SDK_INT >= 30) {
                window.setDecorFitsSystemWindows(false)
                window.statusBarColor = Color.TRANSPARENT
                window.navigationBarColor = Color.TRANSPARENT
                if (Build.VERSION.SDK_INT >= 29) {
                    window.isNavigationBarContrastEnforced = false
                }
                root.setOnApplyWindowInsetsListener { v, insets ->
                    val bars = insets.getInsets(
                        WindowInsets.Type.systemBars() or WindowInsets.Type.ime()
                    )
                    v.setPadding(bars.left, bars.top, bars.right, bars.bottom)
                    insets
                }
            }
            applyBackdropBlur(window)
        }
        if (initialErrors.hasErrors) {
            showConnectionErrors(initialErrors)
            sheetScroll.post { sheetScroll.smoothScrollTo(0, 0) }
        }
    }

    private fun applyBackdropBlur(window: Window) {
        val scrim = activity.getColor(R.color.sheet_scrim)
        if (GlassBackdrop.enableSystemBlur(activity, window)) {
            root.setBackgroundColor(scrim)
            return
        }
        val blurred = GlassBackdrop.captureBlurredBackground(activity)
        if (blurred == null) {
            root.setBackgroundColor(scrim)
            return
        }
        blurredBackground = blurred
        val bg = BitmapDrawable(activity.resources, blurred).apply {
            gravity = Gravity.FILL
            setFilterBitmap(true)
        }
        root.background = LayerDrawable(arrayOf(bg, ColorDrawable(scrim)))
    }

    private fun bindViews() {
        root = dialog.findViewById(R.id.sheetRoot)
        sheetScroll = dialog.findViewById(R.id.sheetScroll)
        hostField = dialog.findViewById(R.id.hostField)
        portField = dialog.findViewById(R.id.portField)
        nameField = dialog.findViewById(R.id.nameField)
        hostError = dialog.findViewById(R.id.hostError)
        portError = dialog.findViewById(R.id.portError)
        quicSwitch = dialog.findViewById(R.id.quicSwitch)
        clipboardSwitch = dialog.findViewById(R.id.clipboardSwitch)
        invertYSwitch = dialog.findViewById(R.id.invertYSwitch)
        invertXSwitch = dialog.findViewById(R.id.invertXSwitch)
        scrollYField = dialog.findViewById(R.id.scrollYField)
        scrollXField = dialog.findViewById(R.id.scrollXField)
        scrollYError = dialog.findViewById(R.id.scrollYError)
        scrollXError = dialog.findViewById(R.id.scrollXError)
        dialog.findViewById<TextView>(R.id.versionText).text =
            activity.getString(R.string.version_format, versionName())
    }

    private fun restoreValues() {
        hostField.setText(settings.host)
        portField.setText(settings.port)
        nameField.setText(settings.name)
        quicSwitch.isChecked = settings.quic
        clipboardSwitch.isChecked = settings.clipboard
        invertYSwitch.isChecked = settings.invertY
        invertXSwitch.isChecked = settings.invertX
        scrollYField.setText(formatScrollScale(settings.scrollY))
        scrollXField.setText(formatScrollScale(settings.scrollX))
    }

    private fun bindListeners() {
        dialog.findViewById<View>(R.id.doneButton).setOnClickListener { close() }
        root.setOnClickListener { close() }
        dialog.findViewById<View>(R.id.resetTrustRow).setOnClickListener {
            confirmResetTrust()
        }
        dialog.setOnKeyListener { _, keyCode, event ->
            if (keyCode == KeyEvent.KEYCODE_BACK && event.action == KeyEvent.ACTION_UP) {
                close()
                true
            } else {
                false
            }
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
        scrollYField.setOnEditorActionListener { _, actionId, _ ->
            if (actionId == EditorInfo.IME_ACTION_NEXT) {
                scrollXField.requestFocus()
                true
            } else {
                false
            }
        }
        scrollXField.setOnEditorActionListener { _, actionId, _ ->
            if (actionId == EditorInfo.IME_ACTION_DONE) {
                hideKeyboard()
                true
            } else {
                false
            }
        }
        hostField.addTextChangedListener(watcher { hostError.visibility = View.GONE })
        portField.addTextChangedListener(watcher { portError.visibility = View.GONE })
        scrollYField.addTextChangedListener(watcher { scrollYError.visibility = View.GONE })
        scrollXField.addTextChangedListener(watcher { scrollXError.visibility = View.GONE })
    }

    private fun watcher(clear: () -> Unit) = object : TextWatcher {
        override fun beforeTextChanged(s: CharSequence?, start: Int, count: Int, after: Int) {}
        override fun onTextChanged(s: CharSequence?, start: Int, before: Int, count: Int) {}
        override fun afterTextChanged(s: Editable?) = clear()
    }

    private fun showConnectionErrors(errors: InputErrors) {
        hostError.text = errors.host ?: ""
        hostError.visibility = if (errors.host != null) View.VISIBLE else View.GONE
        portError.text = errors.port ?: ""
        portError.visibility = if (errors.port != null) View.VISIBLE else View.GONE
    }

    private fun close() {
        val scrollX = validateScrollScale(scrollXField.text.toString())
        val scrollY = validateScrollScale(scrollYField.text.toString())
        val errorText = activity.getString(R.string.scroll_scale_error)
        scrollXError.text = errorText
        scrollYError.text = errorText
        scrollXError.visibility = if (scrollX == null) View.VISIBLE else View.GONE
        scrollYError.visibility = if (scrollY == null) View.VISIBLE else View.GONE
        if (scrollX == null || scrollY == null) return
        val updated = AppSettings(
            host = hostField.text.toString().trim(),
            port = portField.text.toString().trim(),
            name = nameField.text.toString().trim().ifBlank { "Android" },
            quic = quicSwitch.isChecked,
            clipboard = clipboardSwitch.isChecked,
            invertX = invertXSwitch.isChecked,
            invertY = invertYSwitch.isChecked,
            scrollX = scrollX,
            scrollY = scrollY,
        )
        onSaved(updated)
        dialog.dismiss()
    }

    private fun confirmResetTrust() {
        AlertDialog.Builder(activity)
            .setTitle(R.string.action_reset_trust)
            .setMessage(R.string.reset_trust_confirm)
            .setNegativeButton(android.R.string.cancel, null)
            .setPositiveButton(R.string.action_reset_trust) { _, _ ->
                dialog.dismiss()
                onResetTrust()
            }
            .show()
    }

    private fun hideKeyboard() {
        val imm = activity.getSystemService(Context.INPUT_METHOD_SERVICE) as InputMethodManager
        imm.hideSoftInputFromWindow(nameField.windowToken, 0)
    }

    private fun versionName(): String {
        return try {
            val info = activity.packageManager.getPackageInfo(activity.packageName, 0)
            info.versionName ?: "?"
        } catch (e: Exception) {
            "?"
        }
    }
}
