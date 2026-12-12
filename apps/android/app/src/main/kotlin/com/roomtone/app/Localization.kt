package com.roomtone.app

import android.content.Context
import android.content.res.Configuration
import android.content.res.Resources
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.remember
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalResources
import androidx.core.os.LocaleListCompat
import java.util.Locale

private val supportedLocales = BuildConfig.SUPPORTED_LANGUAGES.split(',').map(Locale::forLanguageTag)

internal fun Context.roomtoneResources(configuration: Configuration): Resources {
    val preferences = configuration.locales
    val language = (0 until preferences.size()).asSequence().map { preferences[it] }.firstOrNull { preferred ->
        supportedLocales.any { LocaleListCompat.matchesLanguageAndScript(it, preferred) }
    } ?: Locale.ENGLISH
    if (language == preferences[0]) return resources

    // Android uses the configuration's first locale for plural rules, even for fallback text.
    return createConfigurationContext(Configuration(configuration).apply { setLocale(language) }).resources
}

@Composable
internal fun RoomtoneLanguage(content: @Composable () -> Unit) {
    val context = LocalContext.current
    val configuration = LocalConfiguration.current
    val resources = remember(context, configuration) { context.roomtoneResources(configuration) }
    CompositionLocalProvider(
        LocalResources provides resources,
        LocalConfiguration provides resources.configuration,
        content = content
    )
}
