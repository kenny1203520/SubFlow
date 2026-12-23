package httpapi

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"slices"
	"testing"

	"subflow/internal/application"
	"subflow/internal/chatbot"
	"subflow/internal/chatbot/discord"
	"subflow/internal/chatbot/line"
	"subflow/internal/chatbot/telegram"
	"subflow/internal/domain"
)

// The web side reads this file in its own tests, so a change here fails one of
// the two until both agree. Regenerate with UPDATE_CONTRACT=1.
const webContractPath = "../../chatbot/testdata/web_contract.json"

func TestChatWebContractFixtureMatchesAdapters(t *testing.T) {
	const bindingID = "bindingid000001"
	chat := &application.ChatService{ApplicationURL: func() string { return "https://subflow.example.test" }}
	webURL, err := chat.MiniAppURL(bindingID)
	if err != nil {
		t.Fatal(err)
	}
	contract := struct {
		Platforms    map[string][]domain.ChatPlatformField `json:"platforms"`
		ResponseKeys []string                              `json:"platformResponseKeys"`
		BindingID    string                                `json:"bindingId"`
		SelfMember   string                                `json:"selfMemberId"`
		MiniApps     map[string]string                     `json:"miniApps"`
	}{Platforms: map[string][]domain.ChatPlatformField{}, BindingID: bindingID, SelfMember: application.ChatSelf, MiniApps: map[string]string{}}

	settings := map[string]string{
		telegram.BotNameKey: "subflow_bot", telegram.AppNameKey: "ledger",
		line.LIFFKey: "1234567890-AbCdEfGh", line.LoginChannelKey: "1234567890",
	}
	for _, descriptor := range []chatbot.Descriptor{telegram.Descriptor(), discord.Descriptor(), line.Descriptor()} {
		contract.Platforms[descriptor.Spec.Name] = descriptor.Spec.Fields
		platform, err := descriptor.New(chatbot.Config{Settings: settings})
		if err != nil {
			t.Fatal(err)
		}
		if linker, ok := platform.(chatbot.MiniAppLinker); ok {
			address, ok := linker.MiniAppAddress(webURL, bindingID)
			if !ok {
				t.Fatalf("%s: no mini app address", descriptor.Spec.Name)
			}
			contract.MiniApps[descriptor.Spec.Name] = address
		}
	}

	raw, err := json.Marshal((&ChatAPI{Chat: chat}).platformResponse(application.ChatPlatformView{}))
	if err != nil {
		t.Fatal(err)
	}
	var response map[string]any
	if err := json.Unmarshal(raw, &response); err != nil {
		t.Fatal(err)
	}
	contract.ResponseKeys = slices.Sorted(maps.Keys(response))

	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(contract); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("UPDATE_CONTRACT") == "1" {
		if err := os.WriteFile(webContractPath, encoded.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	stored, err := os.ReadFile(webContractPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(bytes.ReplaceAll(stored, []byte("\r\n"), []byte("\n"))) != encoded.String() {
		t.Fatalf("the chat web contract changed; update the web side, then run with UPDATE_CONTRACT=1:\n%s", encoded.String())
	}
}
