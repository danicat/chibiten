// Copyright 2026 Daniela Petruzalek
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"bytes"
	_ "embed"
	"image"
	"image/png"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/audio/wav"
)

const (
	screenWidth  = 320
	screenHeight = 224
	stageWidth   = 768
	bgWidth      = 512
	groundY      = 176
	posScale     = 16
	jumpVel      = -96
	gravityAcc   = 5
	moveSpeed    = 2
	shotSpeed    = 6
	maxShots     = 12
	numGems      = 6
	numDrones    = 2
	fadeFrames   = 16
)

//chibiten:plane A pal=0
//go:embed assets/stage.png
var stagePNG []byte

//chibiten:plane B pal=1 hscroll=cell
//go:embed assets/bg.png
var bgPNG []byte

//chibiten:plane window pal=2
//go:embed assets/hud.png
var hudPNG []byte

//chibiten:sprite pal=3 frame=16x16
//go:embed assets/sprites.png
var spritesPNG []byte

//chibiten:sfx
//go:embed assets/jump.wav
var jumpWAV []byte

// Read-only literal score lookup table stored in ROM (.rodata, 0 WRAM).
var gemScoreTable = map[int]int{
	0: 100,
	1: 150,
	2: 200,
	3: 250,
	4: 500,
	5: 1000,
}

var gemStartX = [numGems]int{120, 240, 368, 488, 608, 704}
var gemStartY = [numGems]int{124, 92, 124, 84, 124, 92}

type platformRect struct {
	X, Y, W int
}

var stagePlatforms = [6]platformRect{
	{X: 96, Y: 144, W: 80},
	{X: 208, Y: 112, W: 96},
	{X: 336, Y: 144, W: 80},
	{X: 448, Y: 104, W: 96},
	{X: 576, Y: 144, W: 80},
	{X: 672, Y: 112, W: 64},
}

// Compile-time folded sine wave table populated in init() with zero runtime floats.
var bobWaveLUT [64]int

func init() {
	for i := 0; i < len(bobWaveLUT); i++ {
		bobWaveLUT[i] = int(math.Round(math.Sin(float64(i)*2.0*math.Pi/float64(len(bobWaveLUT))) * 4.0))
	}
}

type Shot struct {
	X  int
	Y  int
	VX int
}

type Drone struct {
	X     int
	Y     int
	MinX  int
	MaxX  int
	Dir   int
	Alive bool
}

var sharedAudioCtx *audio.Context

type Game struct {
	loaded     bool
	tick       int
	fadeTick   int
	playerX    int
	playerYSub int
	velYSub    int
	onGround   bool
	facingLeft bool
	moving     bool
	cameraX    int
	score      int
	hudFlash   int

	gems   map[int]uint8
	shots  []Shot
	drones [numDrones]Drone

	stageImg   *ebiten.Image
	bgImg      *ebiten.Image
	bgBands    [3]*ebiten.Image
	hudImg     *ebiten.Image
	spritesImg *ebiten.Image
	frames     [8]*ebiten.Image
	jumpPlayer *audio.Player
}

var demoGame Game

func (g *Game) initState() {
	g.playerX = 48
	g.playerYSub = groundY * posScale
	g.velYSub = 0
	g.onGround = true
	g.facingLeft = false
	g.moving = false
	g.cameraX = 0
	g.fadeTick = 1
	g.score = 0
	g.hudFlash = 0

	g.gems = make(map[int]uint8, 16)
	for i := 0; i < numGems; i++ {
		g.gems[i] = uint8(i % 5)
	}
	g.shots = make([]Shot, 0, 16)
	g.drones[0] = Drone{X: 240, Y: 174, MinX: 184, MaxX: 304, Dir: 1, Alive: true}
	g.drones[1] = Drone{X: 520, Y: 144, MinX: 456, MaxX: 600, Dir: -1, Alive: true}
}

func decodePNGImage(raw []byte) *ebiten.Image {
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		panic("failed to decode embedded png")
	}
	return ebiten.NewImageFromImage(img)
}

func (g *Game) ensureLoaded() {
	if g.loaded {
		return
	}
	g.initState()
	g.stageImg = decodePNGImage(stagePNG)
	g.bgImg = decodePNGImage(bgPNG)
	g.bgBands[0] = g.bgImg.SubImage(image.Rect(0, 24, bgWidth, 72)).(*ebiten.Image)
	g.bgBands[1] = g.bgImg.SubImage(image.Rect(0, 72, bgWidth, 136)).(*ebiten.Image)
	g.bgBands[2] = g.bgImg.SubImage(image.Rect(0, 136, bgWidth, 224)).(*ebiten.Image)
	g.hudImg = decodePNGImage(hudPNG)
	g.spritesImg = decodePNGImage(spritesPNG)
	for i := 0; i < 8; i++ {
		fx := (i & 3) * 16
		fy := (i >> 2) * 16
		g.frames[i] = g.spritesImg.SubImage(image.Rect(fx, fy, fx+16, fy+16)).(*ebiten.Image)
	}

	if sharedAudioCtx == nil {
		sharedAudioCtx = audio.NewContext(44100)
	}
	stream, err := wav.DecodeWithSampleRate(44100, bytes.NewReader(jumpWAV))
	if err != nil {
		panic("failed to decode embedded wav")
	}
	player, err := sharedAudioCtx.NewPlayer(stream)
	if err != nil {
		panic("failed to create audio player")
	}
	g.jumpPlayer = player
	g.loaded = true
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return screenWidth, screenHeight
}

func main() {
	ebiten.SetWindowSize(screenWidth*2, screenHeight*2)
	ebiten.SetWindowTitle("Chibiten Ebitengine Demo")
	if err := ebiten.RunGame(&demoGame); err != nil {
		panic("ebiten game loop failed")
	}
}
