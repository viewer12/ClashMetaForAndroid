@file:Suppress("UNUSED_VARIABLE")

import com.android.build.gradle.AppExtension
import com.android.build.gradle.BaseExtension
import java.net.URL
import java.io.ByteArrayOutputStream
import java.util.*
import java.security.MessageDigest

buildscript {
    repositories {
        mavenCentral()
        google()
        maven("https://raw.githubusercontent.com/MetaCubeX/maven-backup/main/releases")
    }
    dependencies {
        classpath(libs.build.android)
        classpath(libs.build.kotlin.common)
        classpath(libs.build.kotlin.serialization)
        classpath(libs.build.ksp)
        classpath(libs.build.golang)
    }
}

subprojects {
    repositories {
        mavenCentral()
        google()
        maven("https://raw.githubusercontent.com/MetaCubeX/maven-backup/main/releases")
    }

    val isApp = name == "app"
    val agentQaSideBySide = providers.gradleProperty("agentQaSideBySide").orNull.toBoolean()
    val tsubasa = providers.gradleProperty("tsubasa").orNull.toBoolean()
    val targetAbis = if (providers.gradleProperty("agentArm64Only").orNull.toBoolean()) {
        listOf("arm64-v8a")
    } else if (tsubasa) {
        listOf("arm64-v8a", "x86_64")
    } else {
        listOf("arm64-v8a", "armeabi-v7a", "x86", "x86_64")
    }

    // Monotonic versionCode derived from git history. Counts every commit reachable
    // from HEAD, so it only grows over time and differs per build/CI checkout.
    // floor(versionCode / 1000) groups builds into "major.minor" blocks; the
    // remainder is the per-release sequence, mirroring the upstream 2.11.32 -> 211032
    // convention (versionCode = major * 10000 + minor * 100 + sequence).
    val buildVersionCode: Int by lazy {
        val base = 211032
        val commits = try {
            val stdout = ByteArrayOutputStream()
            exec {
                commandLine("git", "rev-list", "--count", "HEAD")
                standardOutput = stdout
            }
            stdout.toString().trim().toIntOrNull() ?: 0
        } catch (e: Exception) {
            0
        }
        base + commits
    }

    // The development signing key must stay stable across machines so every
    // build can update previous installs without data loss. If it is missing,
    // fail fast with a hint instead of silently creating a fresh key.
    //
    // Only for builds that will actually be signed with it. This ran on every
    // :app configuration before, which meant a release build — or even the
    // agent module's unit tests — failed on any machine without a debug
    // keystore, including CI runners and anyone building a release from a
    // fresh clone.
    val agentDebugKeystore = file(System.getProperty("user.home") + "/.android/debug.keystore")
    val needsDebugSigningKey = gradle.startParameter.taskNames.any { requested ->
        val task = requested.substringAfterLast(':')
        (task.contains("Debug") || task.equals("build", ignoreCase = true)) &&
            listOf("assemble", "install", "bundle", "package", "build")
                .any { task.startsWith(it, ignoreCase = true) }
    }
    if (isApp && needsDebugSigningKey && !agentDebugKeystore.exists()) {
        throw GradleException(
            "Missing development keystore ${agentDebugKeystore}. " +
            "Copy the repository's backed-up key to this path (see docs/SIGNING.md) " +
            "or restore it from CI secret AGENT_DEBUG_KEYSTORE, otherwise updates " +
            "would lose installed-app data."
        )
    }

    apply(plugin = if (isApp) "com.android.application" else "com.android.library")

    fun queryConfigProperty(key: String): Any? {
        val localProperties = Properties()
        val localPropertiesFile = rootProject.file("local.properties")
        if (localPropertiesFile.exists()) {
            localProperties.load(localPropertiesFile.inputStream())
        } else {
            return null
        }
        return localProperties.getProperty(key)
    }

    extensions.configure<BaseExtension> {
        buildFeatures.buildConfig = true
        defaultConfig {
            if (isApp) {
                val customApplicationId = queryConfigProperty("custom.application.id") as? String?
                applicationId = customApplicationId.takeIf { it?.isNotBlank() == true } ?: "com.github.metacubex.clash"
            }

            project.name.let { name ->
                namespace = if (name == "app") "com.github.kr328.clash"
                else "com.github.kr328.clash.$name"
            }

            minSdk = if (tsubasa) 24 else 21
            buildConfigField("boolean", "TSUBASA", tsubasa.toString())
            targetSdk = 35

            versionName = "2.11.32"
            versionCode = buildVersionCode

            resValue("string", "release_name", "v$versionName")
            resValue("integer", "release_code", "$versionCode")

            ndk {
                abiFilters += targetAbis
            }

            externalNativeBuild {
                cmake {
                    abiFilters(*targetAbis.toTypedArray())
                }
            }

            if (!isApp) {
                consumerProguardFiles("consumer-rules.pro")
            } else {
                setProperty("archivesBaseName", "cmfa-$versionName")
            }
        }

        ndkVersion = "29.0.14206865"

        compileSdkVersion(defaultConfig.targetSdk!!)

        if (isApp) {
            packagingOptions {
                if (tsubasa) jniLibs.useLegacyPackaging = true
                resources {
                    excludes.add("DebugProbesKt.bin")
                }
            }
        }

        productFlavors {
            flavorDimensions("feature")

            val removeSuffix = (queryConfigProperty("remove.suffix") as? String)?.toBoolean() == true

            create("alpha") {
                isDefault = true
                dimension = flavorDimensionList[0]
                if (!removeSuffix) {
                    versionNameSuffix = ".Alpha"
                }


                buildConfigField("boolean", "PREMIUM", "Boolean.parseBoolean(\"false\")")

                resValue("string", "launch_name", "@string/launch_name_alpha")
                resValue("string", "application_name", "@string/application_name_alpha")

                if (isApp && !removeSuffix) {
                    applicationIdSuffix = ".alpha"
                }
            }

            create("meta") {

                dimension = flavorDimensionList[0]
                if (!removeSuffix) {
                    versionNameSuffix = ".Meta"
                }

                buildConfigField("boolean", "PREMIUM", "Boolean.parseBoolean(\"false\")")

                resValue("string", "launch_name", "@string/launch_name_meta")
                resValue("string", "application_name", "@string/application_name_meta")

                if (isApp && !removeSuffix) {
                    applicationIdSuffix = ".meta"
                }
            }

            create("agent") {
                dimension = flavorDimensionList[0]
                // Fork release number, appended to the upstream baseline in
                // versionName above to give e.g. 2.11.32-ai.1. The two move
                // independently on purpose: versionName tracks the upstream
                // version this is built on, this tracks releases made from it.
                // A bare ".AI" could not tell two fork releases apart.
                // Bump per release; reset to -ai.1 after merging a new upstream.
                // See docs/RELEASING.md.
                if (!removeSuffix) {
                    versionNameSuffix = if (agentQaSideBySide) "-ai.4-qa-snell6" else "-ai.4"
                }

                buildConfigField("boolean", "PREMIUM", "Boolean.parseBoolean(\"false\")")

                resValue("string", "launch_name", if (agentQaSideBySide) "Clash Meta AI QA" else "@string/launch_name_agent")
                resValue("string", "application_name", if (agentQaSideBySide) "Clash Meta AI QA" else "@string/application_name_agent")

                if (isApp) {
                    applicationId = if (agentQaSideBySide) "io.github.viewer12.cmfa.agent.qa" else "io.github.viewer12.cmfa.agent"
                }
            }
        }

        sourceSets {
            getByName("meta") {
                java.srcDirs("src/foss/java")
            }
            getByName("alpha") {
                java.srcDirs("src/foss/java")
            }
            getByName("agent") {
                java.srcDirs("src/foss/java")
            }
        }

        signingConfigs {
            create("agentDebug") {
                // CI restores this development-only key from the repository's private
                // Actions cache. Use an explicit path so every module signs with it.
                storeFile = file("${System.getProperty("user.home")}/.android/debug.keystore")
                storePassword = "android"
                keyAlias = "androiddebugkey"
                keyPassword = "android"
            }

            if (isApp) {
                // Debug/release signing identity must be stable for updates to install
                // without wiping app data. The keystore backup workflow is documented in
                // docs/SIGNING.md; CI restores the same key from AGENT_DEBUG_KEYSTORE.
                val debugKeystore = file(System.getProperty("user.home") + "/.android/debug.keystore")
                if (debugKeystore.exists()) {
                    val expectedSha256 = providers.gradleProperty("expectedDebugKeySha256").orNull
                    if (expectedSha256 != null) {
                        val actual = debugKeystore.inputStream().use { input ->
                            MessageDigest.getInstance("SHA-256")
                                .digest(input.readBytes())
                                .joinToString("") { "%02x".format(it) }
                        }
                        if (!actual.equals(expectedSha256, ignoreCase = true)) {
                            throw GradleException(
                                "Debug keystore SHA-256 mismatch: expected $expectedSha256, got $actual. " +
                                "Restore the stable key (see docs/SIGNING.md) before building."
                            )
                        }
                    }
                }
            }

            val keystore = rootProject.file("signing.properties")
            if (keystore.exists()) {
                create("release") {
                    val prop = Properties().apply {
                        keystore.inputStream().use(this::load)
                    }

                    // README documents keystore.path, but it was ignored and the
                    // key committed to this repository was used unconditionally.
                    // That file is public, so signing a redistributed build with
                    // it would let anyone forge updates. Honour the property so
                    // the production key can live outside the working tree.
                    val configuredKeystore = prop.getProperty("keystore.path")?.trim()
                    storeFile = if (configuredKeystore.isNullOrEmpty()) {
                        logger.warn(
                            "signing.properties has no keystore.path; falling back to the " +
                            "release.keystore committed in this repository. That key is public — " +
                            "generate your own before distributing builds. See docs/SIGNING.md."
                        )
                        rootProject.file("release.keystore")
                    } else {
                        file(configuredKeystore)
                    }
                    storePassword = prop.getProperty("keystore.password")!!
                    keyAlias = prop.getProperty("key.alias")!!
                    keyPassword = prop.getProperty("key.password")!!
                }
            }
        }

        buildTypes {
            named("release") {
                isMinifyEnabled = isApp
                isShrinkResources = isApp
                // Never silently fall back to the debug key for a release build:
                // that would change the signing identity and break updates.
                val requestedTasks = gradle.startParameter.taskNames.joinToString(" ")
                val buildingRelease = requestedTasks.split(" ").any { it.contains("Release", ignoreCase = true) || it.contains("release", ignoreCase = true) }
                if (buildingRelease) {
                    val releaseConfig = signingConfigs.findByName("release")
                    if (releaseConfig == null) {
                        throw GradleException(
                            "Release builds require signing.properties with the production keystore. " +
                            "See docs/SIGNING.md. Refusing to sign release with the debug key."
                        )
                    }
                    signingConfig = releaseConfig
                } else {
                    signingConfig = signingConfigs.findByName("release") ?: signingConfigs["debug"]
                }
                proguardFiles(
                    getDefaultProguardFile("proguard-android-optimize.txt"),
                    "proguard-rules.pro"
                )
            }
            named("debug") {
                versionNameSuffix = ".debug"
                signingConfig = signingConfigs["agentDebug"]
            }
        }

        buildFeatures.apply {
            dataBinding {
                isEnabled = name != "hideapi"
            }
        }

        if (isApp) {
            this as AppExtension

            splits {
                abi {
                    isEnable = true
                    isUniversalApk = true
                    reset()
                    include(*targetAbis.toTypedArray())
                }
            }

            // archivesBaseName is fixed at defaultConfig time, before flavor
            // suffixes exist, so it produced cmfa-2.11.32-… for every fork
            // release — two releases, identical filenames, colliding in a
            // downloads folder. variant.versionName is the resolved one.
            applicationVariants.all {
                val variant = this
                outputs.all {
                    val abi = filters
                        .find { it.filterType == com.android.build.OutputFile.ABI }
                        ?.identifier
                        ?: "universal"
                    (this as com.android.build.gradle.internal.api.BaseVariantOutputImpl)
                        .outputFileName =
                        "cmfa-${variant.versionName}-${variant.flavorName}-$abi-${variant.buildType.name}.apk"
                }
            }
        }

        compileOptions {
            sourceCompatibility = JavaVersion.VERSION_21
            targetCompatibility = JavaVersion.VERSION_21
        }
    }
}

task("clean", type = Delete::class) {
    delete(rootProject.buildDir)
}

tasks.wrapper {
    distributionType = Wrapper.DistributionType.ALL

    doLast {
        val sha256 = URL("$distributionUrl.sha256").openStream()
            .use { it.reader().readText().trim() }

        file("gradle/wrapper/gradle-wrapper.properties")
            .appendText("distributionSha256Sum=$sha256")
    }
}
