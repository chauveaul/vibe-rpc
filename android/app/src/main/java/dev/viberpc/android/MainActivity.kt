package dev.viberpc.android

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Dashboard
import androidx.compose.material.icons.rounded.PhonelinkSetup
import androidx.compose.material3.Icon
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationBarItemDefaults
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Brush
import androidx.core.content.ContextCompat
import dev.viberpc.android.ui.ConnectionScreen
import dev.viberpc.android.ui.DashboardScreen
import dev.viberpc.android.ui.VibeController
import dev.viberpc.android.ui.theme.VibeColors
import dev.viberpc.android.ui.theme.VibeRpcTheme

class MainActivity : ComponentActivity() {
    private lateinit var controller: VibeController

    private val requestNotifPerm = registerForActivityResult(
        ActivityResultContracts.RequestPermission(),
    ) { _ ->
        controller.ensureMonitorRunning(this)
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        // Bar icons follow the system light/dark mode, matching the Material You theme.
        enableEdgeToEdge()
        val app = application as VibeApp
        controller = VibeController(app)

        handlePairingIntent(intent)
        maybeRequestNotifications()

        setContent {
            VibeRpcTheme {
                VibeRoot(controller = controller)
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        handlePairingIntent(intent)
    }

    override fun onResume() {
        super.onResume()
        controller.refreshAll(silent = true)
        controller.ensureMonitorRunning(this)
    }

    private fun handlePairingIntent(intent: Intent?) {
        val data = intent?.data ?: return
        if (data.scheme == "viberpc" && data.host == "pair") {
            controller.importPairingUri(data.toString())
        }
    }

    private fun maybeRequestNotifications() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            val granted = ContextCompat.checkSelfPermission(
                this,
                Manifest.permission.POST_NOTIFICATIONS,
            ) == PackageManager.PERMISSION_GRANTED
            if (!granted) {
                requestNotifPerm.launch(Manifest.permission.POST_NOTIFICATIONS)
            }
        }
    }
}

@Composable
private fun VibeRoot(controller: VibeController) {
    var tab by remember { mutableIntStateOf(0) }

    LaunchedEffect(Unit) {
        controller.refreshAll(silent = true)
    }

    Scaffold(
        containerColor = VibeColors.Bg,
        bottomBar = {
            NavigationBar(containerColor = VibeColors.Surface) {
                NavigationBarItem(
                    selected = tab == 0,
                    onClick = { tab = 0 },
                    icon = { Icon(Icons.Rounded.Dashboard, contentDescription = "Dashboard") },
                    label = { Text("Dashboard") },
                    colors = NavigationBarItemDefaults.colors(
                        selectedIconColor = VibeColors.Text,
                        selectedTextColor = VibeColors.Text,
                        unselectedIconColor = VibeColors.TextMute,
                        unselectedTextColor = VibeColors.TextMute,
                        indicatorColor = VibeColors.Veil2,
                    ),
                )
                NavigationBarItem(
                    selected = tab == 1,
                    onClick = { tab = 1 },
                    icon = { Icon(Icons.Rounded.PhonelinkSetup, contentDescription = "PC Link") },
                    label = { Text("PC Link") },
                    colors = NavigationBarItemDefaults.colors(
                        selectedIconColor = VibeColors.Text,
                        selectedTextColor = VibeColors.Text,
                        unselectedIconColor = VibeColors.TextMute,
                        unselectedTextColor = VibeColors.TextMute,
                        indicatorColor = VibeColors.Veil2,
                    ),
                )
            }
        },
    ) { innerPadding ->
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(
                    Brush.verticalGradient(
                        colors = listOf(VibeColors.BgTop, VibeColors.Bg),
                    ),
                )
                .padding(innerPadding),
        ) {
            when (tab) {
                0 -> DashboardScreen(controller = controller, onOpenConnect = { tab = 1 })
                else -> ConnectionScreen(controller = controller)
            }
        }
    }
}
