package com.roomtone.app

import android.content.res.Configuration
import android.content.res.Resources
import android.os.LocaleList
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class LocalizationTest {
    @Test
    fun unsupportedLanguageUsesEnglishResources() {
        val english = resourcesFor("fr-FR")
        assertEquals("Listen now", english.getString(R.string.listen_now))
        assertEquals("2 tracks", english.getQuantityString(R.plurals.track_count, 2, 2))
        assertEquals("0 tracks", english.getQuantityString(R.plurals.track_count, 0, 0))
    }

    @Test
    fun russianUsesLocalizedCountsAndStatistics() {
        val russian = resourcesFor("fr-FR,ru-RU")
        assertEquals("Активность по дням", russian.getString(R.string.stats_daily_activity))
        assertEquals("1 трек", russian.getQuantityString(R.plurals.track_count, 1, 1))
        assertEquals("2 трека", russian.getQuantityString(R.plurals.track_count, 2, 2))
        assertEquals("5 треков", russian.getQuantityString(R.plurals.track_count, 5, 5))
    }

    private fun resourcesFor(languages: String): Resources {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val config = Configuration(context.resources.configuration)
        config.setLocales(LocaleList.forLanguageTags(languages))
        return context.createConfigurationContext(config).roomtoneResources(config)
    }
}
