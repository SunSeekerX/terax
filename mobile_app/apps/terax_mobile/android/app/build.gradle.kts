import java.io.FileInputStream
import java.util.Properties
import org.gradle.api.GradleException

plugins {
    id("com.android.application")
    // The Flutter Gradle Plugin must be applied after the Android and Kotlin Gradle plugins.
    id("dev.flutter.flutter-gradle-plugin")
}

val keystorePropertiesFile = rootProject.file("key.properties")
val keystoreProperties = Properties().apply {
    if (keystorePropertiesFile.exists()) {
        FileInputStream(keystorePropertiesFile).use { load(it) }
    }
}

fun signingProp(propKey: String, envKey: String): String =
    (keystoreProperties.getProperty(propKey) ?: System.getenv(envKey) ?: "").trim()

val releaseStoreFilePath = signingProp("storeFile", "TERAX_KEYSTORE_PATH")
val releaseStorePassword = signingProp("storePassword", "TERAX_KEYSTORE_PASSWORD")
val releaseKeyAlias = signingProp("keyAlias", "TERAX_KEY_ALIAS")
val releaseKeyPassword = signingProp("keyPassword", "TERAX_KEY_PASSWORD")
val hasReleaseSigning = releaseStoreFilePath.isNotEmpty() &&
    releaseStorePassword.isNotEmpty() &&
    releaseKeyAlias.isNotEmpty() &&
    releaseKeyPassword.isNotEmpty()

val isReleaseBuildRequested = gradle.startParameter.taskNames.any {
    it.contains("Release", ignoreCase = true) || it.contains("Bundle", ignoreCase = true)
}

android {
    namespace = "com.terax.terax_mobile"
    compileSdk = flutter.compileSdkVersion
    ndkVersion = flutter.ndkVersion

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    defaultConfig {
        applicationId = "com.terax.terax_mobile"
        minSdk = flutter.minSdkVersion
        targetSdk = flutter.targetSdkVersion
        versionCode = flutter.versionCode
        versionName = flutter.versionName
    }

    signingConfigs {
        if (hasReleaseSigning) {
            val resolvedStore = rootProject.file(releaseStoreFilePath)
            if (isReleaseBuildRequested && !resolvedStore.exists()) {
                throw GradleException("Release keystore file does not exist: ${resolvedStore.absolutePath}")
            }
            create("release") {
                storeFile = resolvedStore
                storePassword = releaseStorePassword
                keyAlias = releaseKeyAlias
                keyPassword = releaseKeyPassword
            }
        }
    }

    buildTypes {
        release {
            if (isReleaseBuildRequested && !hasReleaseSigning) {
                throw GradleException(
                    "Release signing config missing! Configure mobile_app/apps/terax_mobile/android/key.properties " +
                        "(see key.properties.example) or TERAX_KEYSTORE_PATH / TERAX_KEYSTORE_PASSWORD / " +
                        "TERAX_KEY_ALIAS / TERAX_KEY_PASSWORD env vars. Refusing to sign release builds with debug keys."
                )
            }
            if (hasReleaseSigning) {
                signingConfig = signingConfigs.getByName("release")
            }
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(
                getDefaultProguardFile("proguard-android-optimize.txt"),
                "proguard-rules.pro",
            )
        }
    }
}

kotlin {
    compilerOptions {
        jvmTarget = org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17
    }
}

flutter {
    source = "../.."
}
