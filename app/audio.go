package app

import (
	"bytes"
	"io"
	"os"

	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/audio/vorbis"

	"inotia3/res"
)

const sampleRate = 44100

// fadeFrames – délka prolínání hudby a zvuků prostředí (snímky aktualizace, 60/s ≈ 0,75 s).
const fadeFrames = 45

// fading – dohrávající stopa, která se ztišuje.
type fading struct {
	p       *audio.Player
	k       float64 // zbývající podíl hlasitosti 1 → 0
	ambient bool
}

// Audio – přehrávání hudby (OGG Vorbis z dat hry).
type Audio struct {
	r   *res.Res
	ctx *audio.Context
	bgm *audio.Player
	cur int
	err string
	se  map[string][]byte

	amb     *audio.Player
	ambName string
	bgmK    float64 // náběh nové hudby 0 → 1
	ambK    float64 // náběh zvuků prostředí 0 → 1
	old     []fading
	// hlasitost 0–1 (nastavení)
	MusicVol   float64
	SoundVol   float64
	AmbientVol float64
}

func NewAudio(resources *res.Res) *Audio {
	player := &Audio{r: resources, cur: -1, se: map[string][]byte{}, MusicVol: 0.6, SoundVol: 0.7, AmbientVol: 0.4}
	if os.Getenv("INOTIA3_NOAUDIO") != "" {
		return player
	}
	player.ctx = audio.CurrentContext()
	if player.ctx == nil {
		player.ctx = audio.NewContext(sampleRate)
	}
	return player
}

func (player *Audio) Current() int { return player.cur }
func (player *Audio) Err() string  { return player.err }

// PlayBGM přehraje hudbu podle čísla (res.BGMNames) ve smyčce.
func (player *Audio) PlayBGM(i int) {
	if i == player.cur && player.bgm != nil && player.bgm.IsPlaying() {
		return
	}
	player.StopBGM()
	if player.ctx == nil || i < 0 || i >= len(res.BGMNames) {
		return
	}
	b, err := player.r.A.Get(res.BGMNames[i] + ".ogg")
	if err != nil {
		player.err = err.Error()
		return
	}
	stream, err := vorbis.DecodeWithSampleRate(sampleRate, bytes.NewReader(b))
	if err != nil {
		player.err = err.Error()
		return
	}
	p, err := player.ctx.NewPlayer(audio.NewInfiniteLoop(stream, stream.Length()))
	if err != nil {
		player.err = err.Error()
		return
	}
	p.SetVolume(0) // náběh v Update (prolnutí se starou hudbou)
	p.Play()
	player.bgm, player.cur, player.err, player.bgmK = p, i, "", 0
}

// StopBGM – hudba se ztiší a skončí (prolínání při změně mapy).
func (player *Audio) StopBGM() {
	if player.bgm != nil {
		player.old = append(player.old, fading{p: player.bgm, k: player.bgmK})
		player.bgm = nil
	}
	player.cur = -1
}

// Update – každý snímek: náběh nové stopy a ztišení dohrávajících.
func (player *Audio) Update() {
	step := 1.0 / fadeFrames
	if player.bgm != nil && player.bgmK < 1 {
		player.bgmK = min(player.bgmK+step, 1)
		player.bgm.SetVolume(player.MusicVol * player.bgmK)
	}
	if player.amb != nil && player.ambK < 1 {
		player.ambK = min(player.ambK+step, 1)
		player.amb.SetVolume(player.AmbientVol * player.ambK)
	}
	live := player.old[:0]
	for _, f := range player.old {
		if f.k -= step; f.k <= 0 {
			f.p.Close()
			continue
		}
		vol := player.MusicVol
		if f.ambient {
			vol = player.AmbientVol
		}
		f.p.SetVolume(vol * f.k)
		live = append(live, f)
	}
	player.old = live
}

// PlaySE přehraje zvukový efekt podle jména souboru (bez .ogg), např. "UI_MenuOp".
func (player *Audio) PlaySE(name string) { player.PlaySEVol(name, 100) }

// PlaySEVol – SOUNDSYSTEM_PlayWithVolume: hlasitost v procentech (zvuky cizích postav 30 %).
func (player *Audio) PlaySEVol(name string, vol int) {
	if player.ctx == nil {
		return
	}
	pcm, ok := player.se[name]
	if !ok {
		b, err := player.r.A.Get(name + ".ogg")
		if err == nil {
			if stream, err := vorbis.DecodeWithSampleRate(sampleRate, bytes.NewReader(b)); err == nil {
				pcm, _ = io.ReadAll(stream)
			}
		}
		player.se[name] = pcm
	}
	if len(pcm) == 0 {
		return
	}
	p := player.ctx.NewPlayerFromBytes(pcm)
	p.SetVolume(player.SoundVol * float64(vol) / 100)
	p.Play()
}

// PlayAmbient – SOUNDSYSTEM_PlayBGM_Ambient: smyčka zvuků prostředí mapy ("" = vypnout).
func (player *Audio) PlayAmbient(name string) {
	if name == player.ambName && (player.amb != nil || name == "") {
		return
	}
	if player.amb != nil {
		player.old = append(player.old, fading{p: player.amb, k: player.ambK, ambient: true})
		player.amb = nil
	}
	player.ambName = name
	if player.ctx == nil || name == "" {
		return
	}
	b, err := player.r.A.Get(name + ".ogg")
	if err != nil {
		return
	}
	stream, err := vorbis.DecodeWithSampleRate(sampleRate, bytes.NewReader(b))
	if err != nil {
		return
	}
	p, err := player.ctx.NewPlayer(audio.NewInfiniteLoop(stream, stream.Length()))
	if err != nil {
		return
	}
	p.SetVolume(0)
	p.Play()
	player.amb, player.ambK = p, 0
}

// SetVolumes – změna hlasitosti (nastavení): hudba, zvuky, prostředí (vítr, voda, ptáci…).
func (player *Audio) SetVolumes(music, sound, ambient float64) {
	player.MusicVol, player.SoundVol, player.AmbientVol = music, sound, ambient
	if player.bgm != nil {
		player.bgm.SetVolume(music * player.bgmK)
	}
	if player.amb != nil {
		player.amb.SetVolume(ambient * player.ambK)
	}
}
