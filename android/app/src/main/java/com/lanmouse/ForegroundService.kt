package com.lanmouse

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import com.lanmouse.mobile.Mobile
import com.lanmouse.mobile.Session
import com.lanmouse.mobile.StatusListener

class ForegroundService : Service(), StatusListener {
    companion object {
        const val ACTION_START = "com.lanmouse.START"
        const val ACTION_STOP = "com.lanmouse.STOP"
        const val ACTION_RESET_TRUST = "com.lanmouse.RESET_TRUST"
        const val ACTION_STATUS = "com.lanmouse.STATUS"
        private const val CHANNEL_ID = "lanmouse"
        private const val NOTIFICATION_ID = 1

        @Volatile private var lastState = "stopped"
        @Volatile private var lastDetail = ""

        fun currentStatus(): Pair<String, String> = lastState to lastDetail
    }

    private var session: Session? = null
    private var bridge: MobileBackendImpl? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        createChannel()
        ClipboardBridge.start(applicationContext) {
            session?.notifyClipboardChanged()
        }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                stopSession()
                stopSelf()
            }
            ACTION_RESET_TRUST -> {
                val s = session
                stopSession()
                s?.resetTrust()
                stopSelf()
            }
            ACTION_START -> {
                startForegroundCompat()
                startSession(intent)
            }
        }
        return START_NOT_STICKY
    }

    private fun startSession(intent: Intent) {
        stopSession()
        val host = intent.getStringExtra("host") ?: return
        val port = intent.getIntExtra("port", 24800)
        val name = intent.getStringExtra("name") ?: "Android"
        val quic = intent.getBooleanExtra("quic", true)
        val clipboard = intent.getBooleanExtra("clipboard", true)
        val scrollX = intent.getDoubleExtra("scroll_x", 1.0)
        val scrollY = intent.getDoubleExtra("scroll_y", 1.0)
        val invertX = intent.getBooleanExtra("invert_x", false)
        val invertY = intent.getBooleanExtra("invert_y", false)
        val b = MobileBackendImpl(applicationContext, clipboard)
        val s = Mobile.newSession(b)
        s.setOptions(quic, scrollX, scrollY, invertX, invertY)
        s.setStatusListener(this)
        session = s
        bridge = b
        Thread {
            val err = s.start(host, port.toLong(), name, filesDir.absolutePath)
            if (err.isNotEmpty()) onStatus("stopped", err)
        }.start()
    }

    private fun stopSession() {
        val s = session
        session = null
        if (s != null) {
            s.stop()
        }
        bridge?.shutdown()
        bridge = null
        lastState = "stopped"
        lastDetail = ""
    }

    override fun onStatus(state: String, detail: String) {
        lastState = state
        lastDetail = detail
        updateNotification(state, detail)
        val i = Intent(ACTION_STATUS).setPackage(packageName)
        i.putExtra("state", state)
        i.putExtra("detail", detail)
        sendBroadcast(i)
    }

    private fun updateNotification(state: String, detail: String) {
        val nm = getSystemService(NotificationManager::class.java)
        nm.notify(NOTIFICATION_ID, buildNotification(state, detail))
    }

    private fun buildNotification(state: String, detail: String): Notification {
        val open = PendingIntent.getActivity(
            this, 0, Intent(this, MainActivity::class.java),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
        )
        val stop = PendingIntent.getService(
            this, 1,
            Intent(this, ForegroundService::class.java).apply { action = ACTION_STOP },
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
        )
        val text = if (detail.isBlank()) state else "$state · $detail"
        return Notification.Builder(this, CHANNEL_ID)
            .setSmallIcon(android.R.drawable.stat_sys_data_bluetooth)
            .setContentTitle("Lan Mouse")
            .setContentText(text)
            .setStyle(Notification.BigTextStyle().bigText(text))
            .setContentIntent(open)
            .addAction(Notification.Action.Builder(null, "断开", stop).build())
            .setOngoing(true)
            .build()
    }

    private fun startForegroundCompat() {
        val n = buildNotification("connecting", "")
        if (Build.VERSION.SDK_INT >= 29) {
            startForeground(NOTIFICATION_ID, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_CONNECTED_DEVICE)
        } else {
            startForeground(NOTIFICATION_ID, n)
        }
    }

    private fun createChannel() {
        val nm = getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(
            NotificationChannel(CHANNEL_ID, "Lan Mouse", NotificationManager.IMPORTANCE_LOW)
        )
    }

    override fun onDestroy() {
        stopSession()
        ClipboardBridge.stop()
        super.onDestroy()
    }
}
