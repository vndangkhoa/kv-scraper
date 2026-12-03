package demo

import (
	"encoding/json"
	"net/http"
	"strings"

	"kv-scraper/internal/model"
)

type demoItem struct {
	ID         string `json:"_id"`
	Name       string `json:"name"`
	OriginName string `json:"origin_name"`
	Slug       string `json:"slug"`
	PosterURL  string `json:"poster_url"`
	ThumbURL   string `json:"thumb_url"`
	Year       int    `json:"year"`
	Quality    string `json:"quality"`
	Lang       string `json:"lang"`
	Time       string `json:"time"`
	Content    string `json:"content"`
	Category   []struct {
		Name string `json:"name"`
	} `json:"category"`
	Country []struct {
		Name string `json:"name"`
	} `json:"country"`
	TMDB struct {
		ID int `json:"id"`
	} `json:"tmdb"`
	Episodes []struct {
		ServerName string `json:"server_name"`
		ServerData []struct {
			Name      string `json:"name"`
			Slug      string `json:"slug"`
			LinkM3U8  string `json:"link_m3u8"`
			Subtitles []struct {
				Label   string `json:"label"`
				Lang    string `json:"lang"`
				URL     string `json:"url"`
				Default bool   `json:"default,omitempty"`
			} `json:"subtitles,omitempty"`
		} `json:"server_data"`
	} `json:"episodes"`
}

func mirrorAData() []demoItem {
	return []demoItem{
		{
			ID:         "open-bbb-a",
			Name:       "Big Buck Bunny",
			OriginName: "Big Buck Bunny (Blender Open Movie)",
			Slug:       "big-buck-bunny",
			PosterURL:  "https://peach.blender.org/wp-content/uploads/title_anouncement.jpg?x11217",
			ThumbURL:   "https://peach.blender.org/wp-content/uploads/title_anouncement.jpg?x11217",
			Year:       2008,
			Quality:    "1080p",
			Lang:       "English",
			Time:       "10m",
			Content:    "Blender Foundation Creative Commons open animated short film.",
			Category:   []struct{ Name string `json:"name"` }{{Name: "Hoạt Hình"}, {Name: "Hài Hước"}},
			Country:    []struct{ Name string `json:"name"` }{{Name: "Hà Lan"}},
			TMDB:       struct{ ID int `json:"id"` }{ID: 10378},
			Episodes: []struct {
				ServerName string `json:"server_name"`
				ServerData []struct {
					Name      string `json:"name"`
					Slug      string `json:"slug"`
					LinkM3U8  string `json:"link_m3u8"`
					Subtitles []struct {
						Label   string `json:"label"`
						Lang    string `json:"lang"`
						URL     string `json:"url"`
						Default bool   `json:"default,omitempty"`
					} `json:"subtitles,omitempty"`
				} `json:"server_data"`
			}{
				{
					ServerName: "HLS Primary",
					ServerData: []struct {
						Name      string `json:"name"`
						Slug      string `json:"slug"`
						LinkM3U8  string `json:"link_m3u8"`
						Subtitles []struct {
							Label   string `json:"label"`
							Lang    string `json:"lang"`
							URL     string `json:"url"`
							Default bool   `json:"default,omitempty"`
						} `json:"subtitles,omitempty"`
					}{
						{Name: "Full Movie", Slug: "full", LinkM3U8: "https://test-streams.mux.dev/x36xhzz/x36xhzz.m3u8"},
					},
				},
			},
		},
		{
			ID:         "open-tos-a",
			Name:       "Tears of Steel",
			OriginName: "Tears of Steel (Blender Open Movie)",
			Slug:       "tears-of-steel",
			PosterURL:  "https://mango.blender.org/wp-content/themes/mango/images/header-image.jpg",
			ThumbURL:   "https://mango.blender.org/wp-content/themes/mango/images/header-image.jpg",
			Year:       2012,
			Quality:    "HD",
			Lang:       "English",
			Time:       "12m",
			Content:    "Open-source sci-fi short produced by the Blender Institute in Amsterdam.",
			Category:   []struct{ Name string `json:"name"` }{{Name: "Viễn Tưởng"}, {Name: "Hành Động"}},
			Country:    []struct{ Name string `json:"name"` }{{Name: "Hà Lan"}},
			TMDB:       struct{ ID int `json:"id"` }{ID: 135812},
			Episodes: []struct {
				ServerName string `json:"server_name"`
				ServerData []struct {
					Name      string `json:"name"`
					Slug      string `json:"slug"`
					LinkM3U8  string `json:"link_m3u8"`
					Subtitles []struct {
						Label   string `json:"label"`
						Lang    string `json:"lang"`
						URL     string `json:"url"`
						Default bool   `json:"default,omitempty"`
					} `json:"subtitles,omitempty"`
				} `json:"server_data"`
			}{
				{
					ServerName: "HLS Primary",
					ServerData: []struct {
						Name      string `json:"name"`
						Slug      string `json:"slug"`
						LinkM3U8  string `json:"link_m3u8"`
						Subtitles []struct {
							Label   string `json:"label"`
							Lang    string `json:"lang"`
							URL     string `json:"url"`
							Default bool   `json:"default,omitempty"`
						} `json:"subtitles,omitempty"`
					}{
						{Name: "Full Movie", Slug: "full", LinkM3U8: "https://demo.unified-streaming.com/k8s/features/stable/video/tears-of-steel/tears-of-steel.ism/.m3u8"},
					},
				},
			},
		},
		{
			ID:         "open-hls-a",
			Name:       "Apple HLS fMP4 Reference",
			OriginName: "BipBop Advanced fMP4",
			Slug:       "hls-reference",
			PosterURL:  "https://developer.apple.com/assets/elements/icons/http-live-streaming/http-live-streaming-96x96_2x.png",
			ThumbURL:   "https://developer.apple.com/assets/elements/icons/http-live-streaming/http-live-streaming-96x96_2x.png",
			Year:       2024,
			Quality:    "1080p",
			Lang:       "Multi-Sub",
			Time:       "10m",
			Content:    "Official Apple HTTP Live Streaming fMP4 multi-variant adaptive bitrate reference stream with subtitles.",
			Category:   []struct{ Name string `json:"name"` }{{Name: "Tài Liệu"}},
			Country:    []struct{ Name string `json:"name"` }{{Name: "Âu Mỹ"}},
			Episodes: []struct {
				ServerName string `json:"server_name"`
				ServerData []struct {
					Name      string `json:"name"`
					Slug      string `json:"slug"`
					LinkM3U8  string `json:"link_m3u8"`
					Subtitles []struct {
						Label   string `json:"label"`
						Lang    string `json:"lang"`
						URL     string `json:"url"`
						Default bool   `json:"default,omitempty"`
					} `json:"subtitles,omitempty"`
				} `json:"server_data"`
			}{
				{
					ServerName: "Apple CDN",
					ServerData: []struct {
						Name      string `json:"name"`
						Slug      string `json:"slug"`
						LinkM3U8  string `json:"link_m3u8"`
						Subtitles []struct {
							Label   string `json:"label"`
							Lang    string `json:"lang"`
							URL     string `json:"url"`
							Default bool   `json:"default,omitempty"`
						} `json:"subtitles,omitempty"`
					}{
						{Name: "Master Playlist", Slug: "master", LinkM3U8: "https://devstreaming-cdn.apple.com/videos/streaming/examples/img_bipbop_adv_example_fmp4/master.m3u8"},
					},
				},
			},
		},
	}
}

// mirrorBData returns overlapping movies with different IDs & slugs (plus TMDB/Title match)
// specifically to demonstrate multi-source deduplication & merged server selection.
func mirrorBData() []demoItem {
	items := mirrorAData()[:2]
	items[0].ID = "open-bbb-b"
	items[0].Slug = "big-buck-bunny-cc"
	items[0].Episodes[0].ServerName = "Mirror Backup"
	items[1].ID = "open-tos-b"
	items[1].Slug = "tears-of-steel-cc"
	items[1].Episodes[0].ServerName = "Mirror Backup"
	return items
}

// RegisterDemoRoutes exposes built-in legal Creative Commons demo feeds for testing injection & dedup.
func RegisterDemoRoutes(mux *http.ServeMux) {
	handleMirror := func(prefix string, itemsFn func() []demoItem) {
		mux.HandleFunc(prefix+"/list", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true, "items": itemsFn()})
		})
		mux.HandleFunc(prefix+"/search", func(w http.ResponseWriter, r *http.Request) {
			q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
			var matched []demoItem
			for _, it := range itemsFn() {
				if q == "" || strings.Contains(strings.ToLower(it.Name+" "+it.OriginName), q) {
					matched = append(matched, it)
				}
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true, "items": matched})
		})
		mux.HandleFunc(prefix+"/movie/", func(w http.ResponseWriter, r *http.Request) {
			slug := strings.TrimPrefix(r.URL.Path, prefix+"/movie/")
			slug = strings.Trim(slug, "/")
			for _, it := range itemsFn() {
				if it.Slug == slug {
					w.Header().Set("Content-Type", "application/json")
					_ = json.NewEncoder(w).Encode(map[string]any{"status": true, "movie": it, "episodes": it.Episodes})
					return
				}
			}
			http.Error(w, "not found", http.StatusNotFound)
		})
	}

	handleMirror("/demo/mirror-a", mirrorAData)
	handleMirror("/demo/mirror-b", mirrorBData)
}

// DemoSourceConfigs returns two pre-wired SourceConfigs pointing at /demo/mirror-a & /demo/mirror-b.
func DemoSourceConfigs(selfBaseURL string) []model.SourceConfig {
	base := strings.TrimRight(selfBaseURL, "/")
	return []model.SourceConfig{
		{
			ID:      "open-cinema-a",
			Name:    "Open Cinema Mirror A",
			Enabled: true,
			BaseURL: base + "/demo/mirror-a",
			Endpoints: model.EndpointTemplates{
				HomeURL:     "{baseUrl}/list?page={page}",
				CategoryURL: "{baseUrl}/list?category={category}&page={page}",
				SearchURL:   "{baseUrl}/search?q={query}&page={page}",
				DetailURL:   "{baseUrl}/movie/{slug}",
			},
		},
		{
			ID:      "open-cinema-b",
			Name:    "Open Cinema Mirror B",
			Enabled: true,
			BaseURL: base + "/demo/mirror-b",
			Endpoints: model.EndpointTemplates{
				HomeURL:     "{baseUrl}/list?page={page}",
				CategoryURL: "{baseUrl}/list?category={category}&page={page}",
				SearchURL:   "{baseUrl}/search?q={query}&page={page}",
				DetailURL:   "{baseUrl}/movie/{slug}",
			},
		},
	}
}
