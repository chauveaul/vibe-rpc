plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.plugin.compose")
    id("org.jetbrains.kotlin.plugin.serialization")
    id("org.jlleitschuh.gradle.ktlint")
}

// Kotlin style: ./gradlew :app:ktlintCheck (or ktlintFormat). Rules and
// their exceptions are in android/.editorconfig.
ktlint {
    version.set("1.8.0")
}

// Release builds take their version from the tag: CI passes
// -PvibeVersionName=2.11.2, and the version code follows from it
// (major * 1_000_000 + minor * 1_000 + patch) unless -PvibeVersionCode is set.
val tagVersion = providers.gradleProperty("vibeVersionName").orNull?.removePrefix("v")
val vibeVersionName = tagVersion ?: "1.0.0"
val vibeVersionCode = providers.gradleProperty("vibeVersionCode").orNull?.toInt()
    ?: tagVersion?.let(::versionCodeFor)
    ?: 1

fun versionCodeFor(name: String): Int {
    val parts = name.substringBefore('-').split('.').map { it.toIntOrNull() ?: 0 }
    val (major, minor, patch) = (parts + listOf(0, 0, 0)).take(3)
    require(minor < 1000 && patch < 1000) { "Can't derive a versionCode from $name" }
    return major * 1_000_000 + minor * 1_000 + patch
}

// Release signing comes from the environment, so the keystore never lives in
// the repo. Without ANDROID_KEYSTORE_PATH, assembleRelease gives an unsigned APK.
val releaseKeystore = providers.environmentVariable("ANDROID_KEYSTORE_PATH").orNull?.takeIf { it.isNotBlank() }

android {
    namespace = "dev.viberpc.android"
    compileSdk = 37

    defaultConfig {
        applicationId = "dev.viberpc.android"
        minSdk = 26
        targetSdk = 36
        versionCode = vibeVersionCode
        versionName = vibeVersionName
    }

    signingConfigs {
        if (releaseKeystore != null) {
            create("release") {
                storeFile = file(releaseKeystore)
                storePassword = providers.environmentVariable("ANDROID_KEYSTORE_PASSWORD").orNull
                keyAlias = providers.environmentVariable("ANDROID_KEY_ALIAS").orNull
                keyPassword = providers.environmentVariable("ANDROID_KEY_PASSWORD").orNull
            }
        }
    }

    buildTypes {
        release {
            if (releaseKeystore != null) {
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

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    buildFeatures {
        compose = true
    }

    packaging {
        resources {
            excludes += "/META-INF/{AL2.0,LGPL2.1}"
        }
    }
}

// The notch feed's golden fixtures live at the repo root (testdata/notchfeed,
// written by internal/server/notchfeed_golden_test.go) and are shared with the
// Swift and Python clients, so the unit tests read them in place rather than
// from a copy. Declared as an input so a fixture change reruns the tests.
val notchFeedFixtures = layout.projectDirectory.dir("../../testdata/notchfeed")

tasks.withType<Test>().configureEach {
    inputs.dir(notchFeedFixtures)
        .withPropertyName("notchFeedFixtures")
        .withPathSensitivity(PathSensitivity.RELATIVE)
    systemProperty("vibe.notchfeed.dir", notchFeedFixtures.asFile.absolutePath)
}

dependencies {
    implementation("androidx.core:core-ktx:1.19.1")
    implementation("androidx.activity:activity-compose:1.13.0")
    implementation("androidx.lifecycle:lifecycle-runtime-compose:2.11.0")
    implementation("androidx.compose.ui:ui:1.12.1")
    implementation("androidx.compose.ui:ui-graphics:1.12.1")
    implementation("androidx.compose.ui:ui-tooling-preview:1.12.1")
    implementation("androidx.compose.material3:material3:1.4.0")
    implementation("androidx.compose.material:material-icons-extended:1.7.8")
    implementation("androidx.work:work-runtime-ktx:2.12.0")
    implementation("com.squareup.okhttp3:okhttp:4.12.0")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.11.0")
    implementation("org.jetbrains.kotlinx:kotlinx-serialization-json:1.11.0")

    testImplementation("junit:junit:4.13.2")
}
