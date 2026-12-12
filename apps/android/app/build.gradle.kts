plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("org.jetbrains.kotlin.plugin.compose")
    id("org.jetbrains.kotlin.plugin.serialization")
    id("org.jlleitschuh.gradle.ktlint")
    id("io.gitlab.arturbosch.detekt")
}

val supportedLanguages = listOf("en", "ru")

val roomtoneLicenseAssets = tasks.register<Copy>("copyRoomtoneLicense") {
    from(rootProject.file("../../LICENSE"))
    into(layout.buildDirectory.dir("generated/roomtoneLicense"))
    rename { "Roomtone-AGPL-3.0.txt" }
}

tasks.matching { it.name == "preBuild" }.configureEach { dependsOn(roomtoneLicenseAssets) }

android {
    namespace = "com.roomtone.app"
    compileSdk = 36
    buildToolsVersion = "36.0.0"

    defaultConfig {
        applicationId = "com.roomtone.app"
        minSdk = 26
        targetSdk = 36
        versionCode = providers.gradleProperty("roomtoneVersionCode").orElse("14").get().toInt()
        versionName = providers.gradleProperty("roomtoneVersion").orElse("0.1.12").get()
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
        buildConfigField("String", "SUPPORTED_LANGUAGES", "\"${supportedLanguages.joinToString(",")}\"")
    }

    signingConfigs {
        val filePath = providers.environmentVariable("ROOMTONE_KEYSTORE").orNull
        if (!filePath.isNullOrBlank()) {
            create("production") {
                storeFile = file(filePath)
                storePassword = providers.environmentVariable("ROOMTONE_STORE_PASSWORD").get()
                keyAlias = providers.environmentVariable("ROOMTONE_KEY_ALIAS").get()
                keyPassword = providers.environmentVariable("ROOMTONE_KEY_PASSWORD").get()
            }
        }
    }

    buildTypes {
        release {
            signingConfig = signingConfigs.findByName("production")
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"))
        }
        debug {
            applicationIdSuffix = ".debug"
        }
    }

    buildFeatures {
        compose = true
        buildConfig = true
    }

    androidResources {
        generateLocaleConfig = true
        localeFilters += supportedLanguages.map { tag -> if ('-' in tag) "b+${tag.replace('-', '+')}" else tag }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    sourceSets.getByName("test").resources.srcDir("../../../contracts/examples")
    sourceSets.getByName("main").assets.srcDirs(
        rootProject.file("licenses"),
        layout.buildDirectory.dir("generated/roomtoneLicense")
    )

    lint {
        abortOnError = true
        checkReleaseBuilds = true
        warning += "MissingTranslation"
    }
}

kotlin {
    compilerOptions {
        jvmTarget.set(org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17)
        allWarningsAsErrors.set(true)
    }
}

ktlint {
    android.set(true)
    ignoreFailures.set(false)
}

detekt {
    buildUponDefaultConfig = true
    config.setFrom(rootProject.file("detekt.yml"))
}

dependencyLocking {
    lockAllConfigurations()
}

dependencies {
    val bom = platform("androidx.compose:compose-bom:2026.06.01")
    implementation(bom)
    androidTestImplementation(bom)
    implementation("androidx.activity:activity-compose:1.12.3")
    implementation("androidx.compose.foundation:foundation")
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.material:material-icons-extended:1.7.8")
    implementation("androidx.lifecycle:lifecycle-runtime-compose:2.10.0")
    implementation("androidx.lifecycle:lifecycle-viewmodel-compose:2.10.0")
    implementation("androidx.navigation:navigation-compose:2.9.7")
    implementation("androidx.core:core-ktx:1.17.0")
    implementation("org.jetbrains.kotlinx:kotlinx-serialization-json:1.11.0")
    implementation("com.squareup.okhttp3:okhttp:5.3.2")
    implementation("com.google.guava:guava:33.8.0-android")
    implementation("com.google.zxing:core:3.5.4")
    implementation("io.coil-kt.coil3:coil-compose:3.3.0")
    implementation("io.coil-kt.coil3:coil-network-okhttp:3.3.0")

    val media = "1.11.1"
    implementation("androidx.media3:media3-exoplayer:$media")
    implementation("androidx.media3:media3-datasource-okhttp:$media")
    implementation("androidx.media3:media3-session:$media")
    implementation("androidx.media3:media3-database:$media")

    testImplementation("junit:junit:4.13.2")
    androidTestImplementation("androidx.test.ext:junit:1.3.0")
    androidTestImplementation("androidx.test:runner:1.7.0")
    androidTestImplementation("androidx.test:rules:1.7.0")
    androidTestImplementation("androidx.test.uiautomator:uiautomator:2.4.1")
    androidTestImplementation("androidx.compose.ui:ui-test-junit4")
    debugImplementation("androidx.compose.ui:ui-test-manifest")
}
