package types

type (
	StackSharedInputWrite struct {
		Key     string `json:"key" minLength:"1" maxLength:"128"`
		Content string `json:"content" maxLength:"1048576" writeOnly:"true"`
		Secret  bool   `json:"secret"`
	}

	StackInputBindingWrite struct {
		Override    *string `json:"override,omitempty" maxLength:"1048576" writeOnly:"true"`
		Key         string  `json:"key" minLength:"1" maxLength:"128"`
		Path        string  `json:"path,omitempty" maxLength:"512"`
		ExternalKey string  `json:"externalKey,omitempty" maxLength:"128"`
		Detach      bool    `json:"detach,omitempty"`
	}

	StackSharedInput struct {
		Content  *string             `json:"content,omitempty"`
		Key      string              `json:"key"`
		Bindings []StackInputBinding `json:"bindings"`
		Secret   bool                `json:"secret"`
	}

	StackInputBinding struct {
		Stack         string `json:"stack"`
		Path          string `json:"path"`
		ExternalKey   string `json:"externalKey,omitempty"`
		ExternalName  string `json:"externalName,omitempty"`
		Overridden    bool   `json:"overridden"`
		Pending       bool   `json:"pending"`
		ServiceSource bool   `json:"serviceSource,omitempty"`
	}
)
