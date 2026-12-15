// Say for Android: the Go core (libs/saycore.aar, make android), Say's
// window (the classic look) and the system's look in Material 3 (Jetpack
// Compose); FCM wakes the app, a full-screen notification shows the call.
plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("org.jetbrains.kotlin.plugin.compose")
    id("com.google.gms.google-services") // app/google-services.json, from Firebase (say-b4a73)
}

// Say's version (the tag, v3.0.2) from SAY_VERSION: its name, and its code
// a number that grows with it (3.0.2: 30002).
val sayVersion = (System.getenv("SAY_VERSION") ?: "0.0.0").removePrefix("v")
val sayCode = sayVersion.split(".").map { p -> p.takeWhile(Char::isDigit).toIntOrNull() ?: 0 }
    .plus(listOf(0, 0, 0)).take(3).let { (a, b, c) -> a * 10000 + b * 100 + c }.coerceAtLeast(1)

// The release key (outside the repository: ~/Vault/secrets on the Mac, a
// GitHub secret in CI): SAY_ANDROID_KEYSTORE, SAY_ANDROID_PASSWORD (the
// store's and the key's, alias say). Without them a release is unsigned.
val releaseKeystore: String? = System.getenv("SAY_ANDROID_KEYSTORE")

android {
    namespace = "ru.at.say"
    compileSdk = 35
    defaultConfig {
        applicationId = "ru.at.say"
        minSdk = 26
        targetSdk = 35
        versionCode = sayCode
        versionName = sayVersion
    }
    signingConfigs {
        if (releaseKeystore != null) {
            create("release") {
                storeFile = file(releaseKeystore)
                storePassword = System.getenv("SAY_ANDROID_PASSWORD")
                keyAlias = "say"
                keyPassword = System.getenv("SAY_ANDROID_PASSWORD")
            }
        }
    }
    buildTypes {
        release {
            signingConfig = signingConfigs.findByName("release")
        }
    }
    // An APK for each processor (the core is one library of ~75 MB for each),
    // the library packed: the phone unpacks it once, at the install.
    splits {
        abi {
            isEnable = true
            reset()
            include("arm64-v8a", "armeabi-v7a", "x86_64")
            isUniversalApk = false
        }
    }
    packaging { jniLibs { useLegacyPackaging = true } }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions { jvmTarget = "17" }
    buildFeatures { compose = true }
}

dependencies {
    implementation(files("libs/saycore.aar"))
    implementation(platform("com.google.firebase:firebase-bom:33.7.0"))
    implementation("com.google.firebase:firebase-messaging")
    implementation("androidx.core:core-ktx:1.15.0")
    implementation("androidx.activity:activity-compose:1.9.3")
    implementation(platform("androidx.compose:compose-bom:2024.12.01"))
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.material:material-icons-extended")
    implementation("androidx.compose.ui:ui")
}
