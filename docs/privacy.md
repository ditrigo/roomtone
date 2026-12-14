# Data and network connections

Roomtone stores account settings, signed-in device sessions, playback queues, listening history and user edits in its SQLite database. Navidrome manages the music index, playlists and favourites. Roomtone uses an encryption key for stored music-service credentials. The key, both databases and managed originals are part of the backup workflow. See [backup and recovery](operations.md#резервное-копирование) for what to keep separately.

Android keeps downloaded audio, session data and pending listening events on the device. Web stores local player state and pending listening events in the browser so they can be synced when the connection returns.

The default catalogue uses your own music files and Navidrome. A configured external metadata provider receives the search terms and catalogue identifiers needed for the action. Discovery, if enabled, can send an artist name when the listener opens its tab. The provider does not receive Roomtone passwords, session credentials, playlists or audio. A browser can fetch artwork from HTTPS origins explicitly allowed by the administrator. The provider's terms and network behaviour apply once it is connected.

Caddy can contact certificate authorities when configured for a public hostname. Docker downloads base images and build dependencies during installation or updates. Support reports should use redacted logs and synthetic examples.
