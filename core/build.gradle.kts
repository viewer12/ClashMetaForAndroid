import android.databinding.tool.ext.capitalizeUS
import com.github.kr328.golang.GolangBuildTask
import com.github.kr328.golang.GolangPlugin

plugins {
    kotlin("android")
    id("com.android.library")
    id("kotlinx-serialization")
    id("golang-android")
}

val golangSource = file("src/main/golang/native")
val tsubasa = providers.gradleProperty("tsubasa").orNull.toBoolean()
val goRoot = if (tsubasa) file("build/tsubasa/golang") else file("src/foss/golang")
val agentOnlyBuild = providers.gradleProperty("agentArm64Only")
    .map(String::toBoolean)
    .orElse(false)

golang {
    sourceSets {
        create("alpha") {
            tags.set(listOf("foss","with_gvisor","cmfa"))
            srcDir.set(goRoot)
        }
        create("meta") {
            tags.set(listOf("foss","with_gvisor","cmfa"))
            srcDir.set(goRoot)
        }
        create("agent") {
            tags.set(listOf("foss", "with_gvisor", "cmfa"))
            srcDir.set(goRoot)
        }
        all {
            fileName.set("libclash.so")
            packageName.set("cfa/native")
        }
    }
}

android {
    productFlavors {
        all {
            externalNativeBuild {
                cmake {
                    arguments("-DGO_SOURCE:STRING=${golangSource}")
                    arguments("-DGO_OUTPUT:STRING=${GolangPlugin.outputDirOf(project, null, null)}")
                    arguments("-DFLAVOR_NAME:STRING=$name")
                }
            }
        }
    }

    externalNativeBuild {
        cmake {
            path = file("src/main/cpp/CMakeLists.txt")
        }
    }
}

dependencies {
    implementation(project(":common"))

    implementation(libs.androidx.core)
    implementation(libs.kotlin.coroutine)
    implementation(libs.kotlin.serialization.json)
}

if (tsubasa) {
    android.sourceSets.getByName("main") {
        jniLibs.srcDir("build/tsubasa/jni")
        assets.srcDir("build/tsubasa/assets")
    }
    val prepareTsubasa by tasks.registering(Exec::class) {
        inputs.dir("src/foss/golang")
        inputs.dir("tsubasa")
        outputs.dir(goRoot)
        outputs.dir("build/tsubasa/assets")
        commandLine("python3", "tsubasa/prepare.py")
    }
    tasks.withType<GolangBuildTask>().configureEach { dependsOn(prepareTsubasa) }
    tasks.named("preBuild") { dependsOn(prepareTsubasa) }
    val injectedAbi = providers.gradleProperty("android.injected.build.abi").orNull
    mapOf("arm64-v8a" to ("arm64" to "aarch64"), "x86_64" to ("amd64" to "x86_64")).forEach { (abi, arch) ->
        if (agentOnlyBuild.get() && abi != "arm64-v8a") return@forEach
        if (injectedAbi != null && abi !in injectedAbi.split(",")) return@forEach
        val helper = tasks.register<Exec>("buildYamabiko${arch.first}") {
            val output = file("build/tsubasa/jni/$abi/libyamabiko.so")
            inputs.dir("tsubasa/helper")
            outputs.file(output)
            val compiler = android.ndkDirectory.resolve("toolchains/llvm/prebuilt/linux-x86_64/bin/${arch.second}-linux-android24-clang")
            commandLine("python3", "tsubasa/helper/build.py", output, arch.first, compiler)
        }
        tasks.named("preBuild") { dependsOn(helper) }
    }
}

afterEvaluate {
    tasks.withType(GolangBuildTask::class.java).forEach {
        it.inputs.dir(golangSource)
    }
}

val abis = listOf("arm64-v8a" to "Arm64V8a", "armeabi-v7a" to "ArmeabiV7a", "x86" to "X86", "x86_64" to "X8664")

androidComponents.onVariants { variant ->
    if (agentOnlyBuild.get() && variant.productFlavors.none { it.second == "agent" }) {
        return@onVariants
    }
    val cmakeName = if (variant.buildType == "debug") "Debug" else "RelWithDebInfo"

    abis.forEach { (abi, goAbi) ->
        tasks.configureEach {
            if (name.startsWith("buildCMake$cmakeName[$abi]")) {
                dependsOn("externalGolangBuild${variant.name.capitalizeUS()}$goAbi")
                println("Set up dependency: $name -> externalGolangBuild${variant.name.capitalizeUS()}$goAbi")
            }
        }
    }
}
