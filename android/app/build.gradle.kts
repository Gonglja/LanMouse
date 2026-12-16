plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

val appVersionName = (project.findProperty("lanmouseVersionName") as String?) ?: "1.1.0"
val appVersionCode = (project.findProperty("lanmouseVersionCode") as String?)?.toIntOrNull() ?: 1
val releaseKeystore = System.getenv("ANDROID_KEYSTORE_PATH")

android {
    namespace = "com.lanmouse"
    compileSdk = 35
    buildToolsVersion = "36.0.0"

    defaultConfig {
        applicationId = "com.lanmouse"
        minSdk = 26
        targetSdk = 35
        versionCode = appVersionCode
        versionName = appVersionName
    }
    signingConfigs {
        if (!releaseKeystore.isNullOrBlank()) {
            create("lanmouseRelease") {
                storeFile = file(releaseKeystore)
                storePassword = System.getenv("ANDROID_KEYSTORE_PASSWORD")
                keyAlias = System.getenv("ANDROID_KEY_ALIAS")
                keyPassword = System.getenv("ANDROID_KEY_PASSWORD")
            }
        }
    }
    buildTypes {
        release {
            // Use the configured release keystore when available; otherwise fall
            // back to the debug key so CI artifacts remain installable.
            signingConfig = if (!releaseKeystore.isNullOrBlank()) {
                signingConfigs.getByName("lanmouseRelease")
            } else {
                signingConfigs.getByName("debug")
            }
            isMinifyEnabled = false
        }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions { jvmTarget = "17" }
}

dependencies {
    implementation(files("libs/mobile.aar"))
    testImplementation("junit:junit:4.13.2")
}
