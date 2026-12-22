package dev.viberpc.android.ui

import android.appwidget.AppWidgetManager
import android.content.ComponentName
import android.os.Build
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.viberpc.android.ui.theme.ControlRadius
import dev.viberpc.android.ui.theme.GlassCard
import dev.viberpc.android.ui.theme.StatusDot
import dev.viberpc.android.ui.theme.VibeColors
import dev.viberpc.android.ui.theme.VibeMono
import dev.viberpc.android.widget.HeatmapWidgetProvider
import dev.viberpc.android.widget.LiveStatusWidgetProvider
import dev.viberpc.android.widget.QuotasWidgetProvider
import dev.viberpc.android.widget.RunningSessionsWidgetProvider
import dev.viberpc.android.widget.TodayStatsWidgetProvider

@Composable
fun ConnectionScreen(controller: VibeController) {
    val context = LocalContext.current
    val cfg by controller.config.collectAsState()
    val connected by controller.connected.collectAsState()
    val banner by controller.banner.collectAsState()

    var pairingUri by remember { mutableStateOf("") }
    var host by remember { mutableStateOf(cfg.host) }
    var port by remember { mutableStateOf(cfg.port.toString()) }
    var token by remember { mutableStateOf(cfg.token) }
    var fingerprint by remember { mutableStateOf(cfg.certFingerprint) }
    var pcName by remember { mutableStateOf(cfg.pcName) }

    LaunchedEffect(cfg.host, cfg.port, cfg.token, cfg.certFingerprint, cfg.pcName) {
        host = cfg.host
        port = cfg.port.toString()
        token = cfg.token
        fingerprint = cfg.certFingerprint
        pcName = cfg.pcName
    }

    val fieldColors = OutlinedTextFieldDefaults.colors(
        focusedBorderColor = VibeColors.Accent,
        unfocusedBorderColor = VibeColors.Border,
        focusedTextColor = VibeColors.Text,
        unfocusedTextColor = VibeColors.Text,
        focusedLabelColor = VibeColors.TextSoft,
        unfocusedLabelColor = VibeColors.TextMute,
        cursorColor = VibeColors.Accent,
    )

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 14.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item {
            Column {
                Text("Direct PC Link", color = VibeColors.Text, fontSize = 20.sp, fontWeight = FontWeight.Bold)
                Spacer(Modifier.height(4.dp))
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    StatusDot(color = if (connected) VibeColors.Green else VibeColors.TextMute, size = 8.dp)
                    Text(
                        text = if (connected) {
                            "Connected directly to ${cfg.pcName.ifBlank { cfg.host }}:${cfg.port} · encrypted"
                        } else {
                            "Not connected · direct LAN / Tailscale / USB only"
                        },
                        color = VibeColors.TextMute,
                        fontSize = 12.sp,
                    )
                }
            }
        }

        banner?.let { b ->
            item {
                GlassCard(
                    padding = 12.dp,
                    borderColor = if (b.isError) VibeColors.Coral.copy(alpha = 0.5f) else VibeColors.Green.copy(alpha = 0.5f),
                ) {
                    Text(
                        text = b.message,
                        color = if (b.isError) VibeColors.Coral else VibeColors.Green,
                        fontSize = 12.sp,
                    )
                }
            }
        }

        if (cfg.needsNewPairing) {
            item {
                GlassCard(padding = 12.dp, borderColor = VibeColors.Coral.copy(alpha = 0.5f)) {
                    Text("Pair again to reconnect", color = VibeColors.Text, fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
                    Spacer(Modifier.height(4.dp))
                    Text(
                        text = "The connection to your PC is now encrypted, and this phone was paired before that. " +
                            "Update vibe-rpc on your PC, run `vibe-rpc mobile pair` and paste the new link below.",
                        color = VibeColors.TextMute,
                        fontSize = 12.sp,
                    )
                }
            }
        }

        // Quick Pair via URI
        item {
            GlassCard {
                Text("Quick pair", color = VibeColors.Text, fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
                Spacer(Modifier.height(4.dp))
                Text(
                    text = "Run `vibe-rpc mobile pair` on your PC, then paste the viberpc://pair?... URI below.",
                    color = VibeColors.TextMute,
                    fontSize = 12.sp,
                )
                Spacer(Modifier.height(10.dp))
                OutlinedTextField(
                    value = pairingUri,
                    onValueChange = { pairingUri = it },
                    label = { Text("Pairing URI") },
                    placeholder = { Text("viberpc://pair?auth=…&fp=…&host=192.168.1.42") },
                    singleLine = true,
                    colors = fieldColors,
                    modifier = Modifier.fillMaxWidth(),
                )
                Spacer(Modifier.height(10.dp))
                Button(
                    onClick = {
                        if (controller.importPairingUri(pairingUri)) {
                            pairingUri = ""
                        }
                    },
                    colors = ButtonDefaults.buttonColors(
                        containerColor = VibeColors.Accent,
                        contentColor = VibeColors.OnAccent,
                    ),
                    shape = RoundedCornerShape(ControlRadius),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text("Import & Connect", fontWeight = FontWeight.SemiBold)
                }
            }
        }

        // Manual direct PC settings
        item {
            GlassCard {
                Text("Manual PC connection", color = VibeColors.Text, fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
                Spacer(Modifier.height(10.dp))
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(
                        value = host,
                        onValueChange = { host = it },
                        label = { Text("PC IP / Host") },
                        placeholder = { Text("192.168.1.42") },
                        singleLine = true,
                        colors = fieldColors,
                        modifier = Modifier.weight(2f),
                    )
                    OutlinedTextField(
                        value = port,
                        onValueChange = { port = it },
                        label = { Text("Port") },
                        singleLine = true,
                        colors = fieldColors,
                        modifier = Modifier.weight(1f),
                    )
                }
                Spacer(Modifier.height(8.dp))
                OutlinedTextField(
                    value = token,
                    onValueChange = { token = it },
                    label = { Text("Bearer Token") },
                    singleLine = true,
                    visualTransformation = PasswordVisualTransformation(),
                    colors = fieldColors,
                    modifier = Modifier.fillMaxWidth(),
                )
                Spacer(Modifier.height(8.dp))
                OutlinedTextField(
                    value = fingerprint,
                    onValueChange = { fingerprint = it },
                    label = { Text("Certificate fingerprint (SHA-256)") },
                    singleLine = true,
                    colors = fieldColors,
                    modifier = Modifier.fillMaxWidth(),
                )
                Spacer(Modifier.height(8.dp))
                OutlinedTextField(
                    value = pcName,
                    onValueChange = { pcName = it },
                    label = { Text("PC Label (optional)") },
                    singleLine = true,
                    colors = fieldColors,
                    modifier = Modifier.fillMaxWidth(),
                )
                Spacer(Modifier.height(12.dp))
                Button(
                    onClick = { controller.saveAndTestConnection(host, port, token, fingerprint, pcName) },
                    colors = ButtonDefaults.buttonColors(
                        containerColor = VibeColors.Accent,
                        contentColor = VibeColors.OnAccent,
                    ),
                    shape = RoundedCornerShape(ControlRadius),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text("Save & Test Connection", fontWeight = FontWeight.SemiBold)
                }
                Spacer(Modifier.height(8.dp))
                Text(
                    text = "Over USB without Wi-Fi: run `adb reverse tcp:47476 tcp:47476` and set Host to `127.0.0.1`.",
                    color = VibeColors.TextMute,
                    fontFamily = VibeMono,
                    fontSize = 11.sp,
                )
            }
        }

        // VibeNotch-parity Notifications
        item {
            GlassCard {
                Text("Notch-parity notifications", color = VibeColors.Text, fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
                Spacer(Modifier.height(4.dp))
                Text(
                    text = "Streamed directly from your PC over SSE — no Firebase, no push relay, no third-party servers.",
                    color = VibeColors.TextMute,
                    fontSize = 12.sp,
                )
                Spacer(Modifier.height(10.dp))
                ToggleRow(
                    title = "Live background monitor",
                    subtitle = "Keeps direct SSE stream open for instant alerts & live widgets",
                    checked = cfg.liveMonitoring,
                    onCheckedChange = { controller.updateNotificationPrefs(liveMonitoring = it) },
                )
                ToggleRow(
                    title = "Permission & question alerts",
                    subtitle = "High-priority heads-up alert when an agent waits for you",
                    checked = cfg.notifyAttention,
                    onCheckedChange = { controller.updateNotificationPrefs(notifyAttention = it) },
                )
                ToggleRow(
                    title = "Turn finished alerts",
                    subtitle = "Notify when an agent finishes a long turn",
                    checked = cfg.notifyFinished,
                    onCheckedChange = { controller.updateNotificationPrefs(notifyFinished = it) },
                )
                ToggleRow(
                    title = "Usage limit reset alerts",
                    subtitle = "Notify when Claude or Antigravity 5h/7d quotas reset",
                    checked = cfg.notifyLimitResets,
                    onCheckedChange = { controller.updateNotificationPrefs(notifyLimitResets = it) },
                )
            }
        }

        // Home Screen Widgets
        item {
            GlassCard {
                Text("Home screen widgets", color = VibeColors.Text, fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
                Spacer(Modifier.height(4.dp))
                Text(
                    text = "Pin any dashboard component directly to your Android home screen, " +
                        "or long-press your home screen → Widgets → vibe-rpc.",
                    color = VibeColors.TextMute,
                    fontSize = 12.sp,
                )
                Spacer(Modifier.height(10.dp))
                val widgets = listOf(
                    "Last 12 Months Heatmap" to HeatmapWidgetProvider::class.java,
                    "Live Status" to LiveStatusWidgetProvider::class.java,
                    "Usage Quotas" to QuotasWidgetProvider::class.java,
                    "Today & Streak" to TodayStatsWidgetProvider::class.java,
                    "Running Sessions" to RunningSessionsWidgetProvider::class.java,
                )
                widgets.forEach { (label, cls) ->
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(44.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(label, color = VibeColors.TextSoft, fontSize = 13.sp, modifier = Modifier.weight(1f))
                        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                            OutlinedButton(
                                onClick = {
                                    val mgr = AppWidgetManager.getInstance(context)
                                    if (mgr.isRequestPinAppWidgetSupported) {
                                        mgr.requestPinAppWidget(ComponentName(context, cls), null, null)
                                    }
                                },
                                shape = RoundedCornerShape(8.dp),
                            ) {
                                Text("Add", color = VibeColors.Text, fontSize = 12.sp)
                            }
                        }
                    }
                }
            }
        }

        item { Spacer(Modifier.height(16.dp)) }
    }
}

@Composable
private fun ToggleRow(
    title: String,
    subtitle: String,
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .height(56.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(modifier = Modifier.weight(1f)) {
            Text(title, color = VibeColors.Text, fontSize = 13.sp, fontWeight = FontWeight.Medium)
            Text(subtitle, color = VibeColors.TextMute, fontSize = 11.sp)
        }
        Spacer(Modifier.width(8.dp))
        Switch(checked = checked, onCheckedChange = onCheckedChange)
    }
}
