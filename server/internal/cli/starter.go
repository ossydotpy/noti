package cli

import (
	"gopkg.in/yaml.v3"
)

type starterFile struct {
	Projects []starterProject `yaml:"projects"`
}

type starterProject struct {
	Slug      string            `yaml:"slug"`
	Name      string            `yaml:"name"`
	Providers []starterProvider `yaml:"providers"`
	Templates []starterTemplate `yaml:"templates"`
	Topics    []starterTopic    `yaml:"topics"`
}

type starterProvider struct {
	Type     string            `yaml:"type"`
	Name     string            `yaml:"name"`
	Priority *int              `yaml:"priority"`
	Config   map[string]any    `yaml:"config"`
	Secrets  map[string]string `yaml:"secrets"`
}

type starterTemplate struct {
	Name    string         `yaml:"name"`
	Channel string         `yaml:"channel"`
	Content map[string]any `yaml:"content"`
}

type starterTopic struct {
	Name string `yaml:"name"`
	Slug string `yaml:"slug"`
}

func starterYAML(slug string, name string) ([]byte, error) {
	priority := 0
	document := starterFile{
		Projects: []starterProject{
			{
				Slug: slug,
				Name: name,
				Providers: []starterProvider{
					{
						Type:     "expo",
						Name:     "production",
						Priority: &priority,
						Config:   map[string]any{},
						Secrets:  map[string]string{"access_token": "${EXPO_ACCESS_TOKEN}"},
					},
				},
				Templates: []starterTemplate{
					{
						Name:    "welcome",
						Channel: "*",
						Content: map[string]any{"title": "Welcome", "body": "Hello"},
					},
				},
				Topics: []starterTopic{
					{Name: "Announcements", Slug: "announcements"},
				},
			},
		},
	}
	return yaml.Marshal(document)
}
