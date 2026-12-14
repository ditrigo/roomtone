package model

type Track struct {
	SourceMetadata *SourceMetadata `json:"sourceMetadata,omitempty"`
	ISRCs          []string        `json:"-"`

	GainDB      *float64 `json:"gainDb,omitempty"`
	AlbumGainDB *float64 `json:"albumGainDb,omitempty"`
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Artist      string   `json:"artist"`
	ArtistID    string   `json:"artistId"`
	Album       string   `json:"album"`
	AlbumID     string   `json:"albumId"`
	ArtworkID   string   `json:"artworkId"`
	ArtworkURL  string   `json:"artworkUrl,omitempty"`
	DurationMs  int64    `json:"durationMs"`
	Number      int      `json:"number"`
	Disc        int      `json:"disc"`
	Format      string   `json:"format"`
	MIME        string   `json:"mime"`
	BitRate     int      `json:"bitRate"`
	Favorite    bool     `json:"favorite"`
	Genre       string   `json:"genre,omitempty"`
	Genres      []string `json:"genres,omitempty"`
	Year        int      `json:"year,omitempty"`

	Artists        []ArtistCredit `json:"artists,omitempty"`
	DisplayArtists []ArtistCredit `json:"displayArtists,omitempty"`
}

type Album struct {
	SourceMetadata *SourceMetadata `json:"sourceMetadata,omitempty"`

	ID         string `json:"id"`
	Title      string `json:"title"`
	Artist     string `json:"artist"`
	ArtistID   string `json:"artistId"`
	ArtworkID  string `json:"artworkId"`
	ArtworkURL string `json:"artworkUrl,omitempty"`
	Year       int    `json:"year"`
	TrackCount int    `json:"trackCount"`
	DurationMs int64  `json:"durationMs"`
	Genre      string `json:"genre"`
	Favorite   bool   `json:"favorite"`

	Artists        []ArtistCredit `json:"artists,omitempty"`
	DisplayArtists []ArtistCredit `json:"displayArtists,omitempty"`
}

type ArtistCredit struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type AlbumDetail struct {
	Album
	Tracks []Track `json:"tracks"`
}

type Artist struct {
	SourceMetadata *SourceMetadata `json:"sourceMetadata,omitempty"`

	ID         string `json:"id"`
	Name       string `json:"name"`
	ArtworkID  string `json:"artworkId"`
	ArtworkURL string `json:"artworkUrl,omitempty"`
	AlbumCount int    `json:"albumCount"`
	TrackCount int    `json:"trackCount"`
	Favorite   bool   `json:"favorite"`
}

type ArtistDetail struct {
	Artist
	Albums []Album `json:"albums"`
}

type Playlist struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Owner      string `json:"owner"`
	ArtworkID  string `json:"artworkId"`
	TrackCount int    `json:"trackCount"`
	DurationMs int64  `json:"durationMs"`
	Editable   bool   `json:"editable"`
}

type PlaylistDetail struct {
	Playlist
	Tracks   []Track `json:"tracks"`
	Revision string  `json:"revision"`
}

type Page[T any] struct {
	Items   []T  `json:"items"`
	HasMore bool `json:"hasMore"`
}

type Collection struct {
	Tracks  []Track  `json:"tracks"`
	Albums  []Album  `json:"albums"`
	Artists []Artist `json:"artists"`
}

type Search struct {
	Collection
	HasMore bool `json:"hasMore"`
}

type Home struct {
	NewAlbums []Album `json:"newAlbums"`
	Recent    []Track `json:"recent"`
}

type User struct {
	Name    string `json:"name"`
	Role    string `json:"role"`
	Enabled bool   `json:"enabled"`
}

type Session struct {
	ID        string `json:"id"`
	Device    string `json:"device"`
	CreatedAt int64  `json:"createdAt"`
	LastSeen  int64  `json:"lastSeen"`
	ExpiresAt int64  `json:"expiresAt"`
	Current   bool   `json:"current"`
}

type Settings struct {
	Crossfade       bool   `json:"crossfade"`
	StreamQuality   string `json:"streamQuality"`
	WiFiQuality     string `json:"wifiQuality"`
	MobileQuality   string `json:"mobileQuality"`
	DownloadQuality string `json:"downloadQuality"`
	Scrobble        bool   `json:"scrobble"`
}

type SettingsChange struct {
	StreamQuality   *string `json:"streamQuality"`
	WiFiQuality     *string `json:"wifiQuality"`
	MobileQuality   *string `json:"mobileQuality"`
	DownloadQuality *string `json:"downloadQuality"`
	Crossfade       *bool   `json:"crossfade"`
	Scrobble        *bool   `json:"scrobble"`
}

type Playback struct {
	Revision   int64   `json:"revision"`
	Tracks     []Track `json:"tracks"`
	Index      int     `json:"index"`
	PositionMs int64   `json:"positionMs"`
	Repeat     string  `json:"repeat"`
	Shuffle    bool    `json:"shuffle"`
	Device     string  `json:"device"`
	UpdatedAt  int64   `json:"updatedAt"`
}

func EmptyPlayback() Playback {
	return Playback{Tracks: []Track{}, Index: -1, Repeat: "off"}
}

type PlaybackCursor struct {
	Revision   int64  `json:"revision"`
	Index      int    `json:"index"`
	PositionMs int64  `json:"positionMs"`
	Repeat     string `json:"repeat"`
	Shuffle    bool   `json:"shuffle"`
}

type PlaybackProgress struct {
	PlaybackCursor
	Device    string `json:"device"`
	UpdatedAt int64  `json:"updatedAt"`
}

func (p Playback) Cursor() PlaybackCursor {
	return PlaybackCursor{Revision: p.Revision, Index: p.Index, PositionMs: p.PositionMs, Repeat: p.Repeat, Shuffle: p.Shuffle}
}

func (p *Playback) SetProgress(progress PlaybackProgress) {
	p.Revision = progress.Revision
	p.Index = progress.Index
	p.PositionMs = progress.PositionMs
	p.Repeat = progress.Repeat
	p.Shuffle = progress.Shuffle
	p.Device = progress.Device
	p.UpdatedAt = progress.UpdatedAt
}

type Listen struct {
	PlayID     string `json:"playId"`
	Track      Track  `json:"track"`
	ListenedMs int64  `json:"listenedMs"`
	PlayedAt   int64  `json:"playedAt"`
}

type DailyStats struct {
	Date       string `json:"date"`
	Plays      int    `json:"plays"`
	ListenedMs int64  `json:"listenedMs"`
}

type TrackStats struct {
	Track      Track `json:"track"`
	Plays      int   `json:"plays"`
	ListenedMs int64 `json:"listenedMs"`
}

type ArtistStats struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Plays      int    `json:"plays"`
	ListenedMs int64  `json:"listenedMs"`
}

type Stats struct {
	AudioBytes int64         `json:"audioBytes"`
	Plays      int           `json:"plays"`
	ListenedMs int64         `json:"listenedMs"`
	TrackCount int           `json:"trackCount"`
	Daily      []DailyStats  `json:"daily"`
	TopTracks  []TrackStats  `json:"topTracks"`
	TopArtists []ArtistStats `json:"topArtists"`
}
