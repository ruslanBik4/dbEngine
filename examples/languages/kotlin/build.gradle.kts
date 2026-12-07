plugins {
    kotlin("jvm") version "2.2.20"
    application
}

repositories { mavenCentral() }

val exposed = "1.6.1"
dependencies {
    implementation("org.jetbrains.exposed:exposed-core:$exposed")
    implementation("org.jetbrains.exposed:exposed-jdbc:$exposed")
    implementation("org.jetbrains.exposed:exposed-java-time:$exposed")
    runtimeOnly("org.xerial:sqlite-jdbc:3.50.3.0")
    runtimeOnly("org.slf4j:slf4j-nop:2.0.17")
}

kotlin { jvmToolchain(21) }
application { mainClass.set("MainKt") }
tasks.withType<org.jetbrains.kotlin.gradle.tasks.KotlinCompile> { compilerOptions { allWarningsAsErrors.set(true) } }
