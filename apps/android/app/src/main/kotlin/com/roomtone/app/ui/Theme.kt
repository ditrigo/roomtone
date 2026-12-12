@file:OptIn(androidx.compose.ui.text.ExperimentalTextApi::class)

package com.roomtone.app.ui

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontVariation
import androidx.compose.ui.text.font.FontWeight
import com.roomtone.app.R

val CanvasTone = Color(0xFF151317)
val PanelTone = Color(0xFF211D26)
val DividerTone = Color(0xFF3A323E)
val AccentTone = Color(0xFFFF947E)
val MutedTone = Color(0xFFBEB2C2)

private val colors = darkColorScheme(
    primary = AccentTone,
    onPrimary = Color(0xFF2C1420),
    primaryContainer = Color(0xFF442932),
    onPrimaryContainer = Color(0xFFFFBBAD),
    secondary = Color(0xFFF2B6BE),
    background = CanvasTone,
    onBackground = Color(0xFFFAF5F6),
    surface = CanvasTone,
    onSurface = Color(0xFFFAF5F6),
    surfaceContainer = PanelTone,
    surfaceContainerHigh = Color(0xFF2A252F),
    onSurfaceVariant = MutedTone,
    outline = Color(0xFF736878),
    outlineVariant = DividerTone,
    error = Color(0xFFFF9DA4),
    onError = Color(0xFF471921)
)

private val body = FontFamily(
    Font(R.font.dm_sans, FontWeight.Normal, variationSettings = FontVariation.Settings(FontVariation.weight(450))),
    Font(R.font.dm_sans, FontWeight.SemiBold, variationSettings = FontVariation.Settings(FontVariation.weight(650))),
    Font(R.font.dm_sans, FontWeight.Bold, variationSettings = FontVariation.Settings(FontVariation.weight(720)))
)
private val display = FontFamily(
    Font(
        R.font.space_grotesk,
        FontWeight.Normal,
        variationSettings = FontVariation.Settings(FontVariation.weight(500))
    ),
    Font(
        R.font.space_grotesk,
        FontWeight.SemiBold,
        variationSettings = FontVariation.Settings(FontVariation.weight(650))
    ),
    Font(R.font.space_grotesk, FontWeight.Bold, variationSettings = FontVariation.Settings(FontVariation.weight(700)))
)
private val standard = Typography()
private val type = Typography(
    displayMedium = standard.displayMedium.copy(fontFamily = display, fontWeight = FontWeight.Bold),
    headlineLarge = standard.headlineLarge.copy(fontFamily = display, fontWeight = FontWeight.Bold),
    headlineMedium = standard.headlineMedium.copy(fontFamily = display, fontWeight = FontWeight.SemiBold),
    headlineSmall = standard.headlineSmall.copy(fontFamily = display, fontWeight = FontWeight.SemiBold),
    titleLarge = standard.titleLarge.copy(fontFamily = display, fontWeight = FontWeight.SemiBold),
    titleMedium = standard.titleMedium.copy(fontFamily = body, fontWeight = FontWeight.Bold),
    titleSmall = standard.titleSmall.copy(fontFamily = body, fontWeight = FontWeight.SemiBold),
    bodyLarge = standard.bodyLarge.copy(fontFamily = body),
    bodyMedium = standard.bodyMedium.copy(fontFamily = body),
    bodySmall = standard.bodySmall.copy(fontFamily = body),
    labelLarge = standard.labelLarge.copy(fontFamily = body, fontWeight = FontWeight.SemiBold),
    labelMedium = standard.labelMedium.copy(fontFamily = body, fontWeight = FontWeight.SemiBold),
    labelSmall = standard.labelSmall.copy(fontFamily = body)
)

@Composable
fun RoomtoneTheme(content: @Composable () -> Unit) {
    MaterialTheme(colorScheme = colors, typography = type, content = content)
}
