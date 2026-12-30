package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// VoiceStudio's desktop compatibility endpoint. Local UI actions only.
// Neither the film nor an imported edit controls the host, port or HTTP headers.
const profilesBase = "http://127.0.0.1:3900/elevenlabs/v1/"

var profileID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)
var profilesClient = &http.Client{
	Timeout:       3 * time.Minute,
	Transport:     &http.Transport{Proxy: nil, DisableCompression: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

type voiceProfile struct {
	ID   string `json:"voice_id"`
	Name string `json:"name"`
}

func profileRequest(endpoint string, body []byte, kind string, maxSize int64) ([]byte, error) {
	method := "GET"
	if body != nil {
		method = "POST"
	}
	req, err := http.NewRequest(method, profilesBase+endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := profilesClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("VoiceStudio unavailable at 127.0.0.1:3900. Start the local desktop backend or use Built-in")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("VoiceStudio returned HTTP %d. Check the local model, profile and access settings", resp.StatusCode)
	}
	media, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || media != kind {
		return nil, fmt.Errorf("unexpected VoiceStudio response type, expected %s", kind)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxSize+1))
	if err != nil || len(data) == 0 || int64(len(data)) > maxSize {
		return nil, fmt.Errorf("empty, oversized or incomplete VoiceStudio response")
	}
	return data, nil
}

func localProfiles() ([]voiceProfile, error) {
	data, err := profileRequest("voices", nil, "application/json", 1<<20)
	if err != nil {
		return nil, err
	}
	var list struct{ Voices []voiceProfile }
	if json.Unmarshal(data, &list) != nil || len(list.Voices) > 2000 {
		return nil, fmt.Errorf("invalid VoiceStudio profile list")
	}
	usable := []voiceProfile{}
	for _, v := range list.Voices {
		if profileID.MatchString(v.ID) && strings.TrimSpace(v.Name) != "" && utf8.RuneCountInString(v.Name) <= 160 {
			usable = append(usable, v)
		}
	}
	if len(usable) == 0 {
		return nil, fmt.Errorf("no usable VoiceStudio profiles found")
	}
	return usable, nil
}

func localProfileSpeech(line spokenLine) ([]byte, error) {
	text := strings.TrimSpace(line.Text)
	if !profileID.MatchString(line.Voice) || len(text) == 0 || strings.ContainsRune(text, 0) || utf8.RuneCountInString(text) > 500 ||
		(line.Language != "hi" && line.Language != "en") || line.Pace < .75 || line.Pace > 1.3 || !validMastering(line.Mastering) {
		return nil, fmt.Errorf("check VoiceStudio profile, language, speed, mastering and 1..500 character text")
	}
	payload, err := json.Marshal(object{"text": text, "language_code": line.Language, "voice_settings": object{"speed": line.Pace}})
	if err != nil {
		return nil, err
	}
	pcm, err := profileRequest("text-to-speech/"+line.Voice+"?output_format=pcm_48000", payload, "audio/pcm", 24<<20-44)
	if err != nil {
		return nil, err
	}
	if len(pcm) < 960 || len(pcm)%2 != 0 {
		return nil, fmt.Errorf("VoiceStudio returned incomplete 48 kHz audio")
	}
	samples := make([]int16, len(pcm)/2)
	if err = binary.Read(bytes.NewReader(pcm), binary.LittleEndian, samples); err != nil {
		return nil, err
	}
	samples, err = finishVoice(samples, line.Mastering)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	out.Write(wavHeader(len(samples), 1))
	if err = binary.Write(&out, binary.LittleEndian, samples); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
