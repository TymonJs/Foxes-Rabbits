package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"log"
	"math"
	"math/rand"
	"strconv"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

const (
	SimWidth                    = 500
	SimHeight                   = 500
	ScreenWidth                 = SimWidth + 200
	ScreenHeight                = SimHeight + 150
	QuadTreeCapacity            = 4
	DefaultInitialRabbits       = 100
	DefaultInitialFoxes         = 30
	DefaultGrassGrowthRate      = 0.01
	DefaultReproductionCooldown = 120
	DefaultMaxGrassAmount       = 3.0
	EnergyLossPerTick           = 0.02
	RabbitEnergyFromGrass       = 2.0
	FoxEnergyFromRabbit         = 50.0
	ReproductionEnergyCost      = 5.0
	MinReproductionEnergy       = 8.0
	AnimalVisionRadius          = 15
)

type Point struct {
	X, Y float64
	Data interface{}
}

type Boundary struct {
	X, Y, W, H float64
}

func (b *Boundary) Contains(p *Point) bool {
	return p.X >= b.X && p.X < b.X+b.W && p.Y >= b.Y && p.Y < b.Y+b.H
}

func (b *Boundary) Intersects(other *Boundary) bool {
	return !(other.X > b.X+b.W || other.X+other.W < b.X || other.Y > b.Y+b.H || other.Y+other.H < b.Y)
}

type QuadTree struct {
	boundary                                   Boundary
	capacity                                   int
	points                                     []*Point
	divided                                    bool
	northwest, northeast, southwest, southeast *QuadTree
}

func NewQuadTree(b Boundary, capacity int) *QuadTree {
	return &QuadTree{
		boundary: b,
		capacity: capacity,
		points:   make([]*Point, 0, capacity),
	}
}

func (qt *QuadTree) subdivide() {
	x, y, w, h := qt.boundary.X, qt.boundary.Y, qt.boundary.W, qt.boundary.H
	hw, hh := w/2, h/2
	qt.northeast = NewQuadTree(Boundary{x + hw, y, hw, hh}, qt.capacity)
	qt.northwest = NewQuadTree(Boundary{x, y, hw, hh}, qt.capacity)
	qt.southeast = NewQuadTree(Boundary{x + hw, y + hh, hw, hh}, qt.capacity)
	qt.southwest = NewQuadTree(Boundary{x, y + hh, hw, hh}, qt.capacity)
	qt.divided = true
}

func (qt *QuadTree) Insert(p *Point) bool {
	if !qt.boundary.Contains(p) {
		return false
	}
	if len(qt.points) < qt.capacity {
		qt.points = append(qt.points, p)
		return true
	}
	if !qt.divided {
		qt.subdivide()
	}
	if qt.northeast.Insert(p) {
		return true
	}
	if qt.northwest.Insert(p) {
		return true
	}
	if qt.southeast.Insert(p) {
		return true
	}
	if qt.southwest.Insert(p) {
		return true
	}
	return false
}

func (qt *QuadTree) Query(b Boundary) []*Point {
	var found []*Point
	if !qt.boundary.Intersects(&b) {
		return found
	}
	for _, p := range qt.points {
		if b.Contains(p) {
			found = append(found, p)
		}
	}
	if qt.divided {
		found = append(found, qt.northwest.Query(b)...)
		found = append(found, qt.northeast.Query(b)...)
		found = append(found, qt.southwest.Query(b)...)
		found = append(found, qt.southeast.Query(b)...)
	}
	return found
}

type Rabbit struct {
	ID           int
	X, Y, Energy float64
	Cooldown     int
}
type Fox struct {
	ID           int
	X, Y, Energy float64
	Cooldown     int
}

type Simulation struct {
	width, height        float64
	grass                []float64
	rabbits              []*Rabbit
	foxes                []*Fox
	initialRabbits       int
	initialFoxes         int
	grassGrowthRate      float64
	ReproductionCooldown int
	maxGrassAmount       float64
	rabbitQuadTree       *QuadTree
	foxQuadTree          *QuadTree
	running              bool
	nextAnimalID         int
	statsHistory         [][3]float64
}

func NewSimulation(w, h float64) *Simulation {
	return &Simulation{
		width: w, height: h, grass: make([]float64, int(w*h)),
		initialRabbits:       DefaultInitialRabbits,
		initialFoxes:         DefaultInitialFoxes,
		grassGrowthRate:      DefaultGrassGrowthRate,
		ReproductionCooldown: DefaultReproductionCooldown,
		maxGrassAmount:       DefaultMaxGrassAmount,
	}
}

func (s *Simulation) Reset() {
	s.rabbits = []*Rabbit{}
	s.foxes = []*Fox{}
	for i := range s.grass {
		s.grass[i] = 0
	}
	s.nextAnimalID = 0
	s.statsHistory = nil
	for i := 0; i < s.initialRabbits; i++ {
		s.AddRabbit(rand.Float64()*s.width, rand.Float64()*s.height, MinReproductionEnergy+1)
	}
	for i := 0; i < s.initialFoxes; i++ {
		s.AddFox(rand.Float64()*s.width, rand.Float64()*s.height, MinReproductionEnergy+1)
	}
}

func (s *Simulation) AddRabbit(x, y, energy float64) {
	s.rabbits = append(s.rabbits, &Rabbit{ID: s.nextAnimalID, X: x, Y: y, Energy: energy})
	s.nextAnimalID++
}

func (s *Simulation) AddFox(x, y, energy float64) {
	s.foxes = append(s.foxes, &Fox{ID: s.nextAnimalID, X: x, Y: y, Energy: energy})
	s.nextAnimalID++
}

func (s *Simulation) Update() {
	if !s.running {
		return
	}
	s.rebuildQuadTrees()
	s.updateGrass()
	s.updateFoxes()
	s.updateRabbits()
	s.recordStats()
}

func (s *Simulation) rebuildQuadTrees() {
	boundary := Boundary{0, 0, s.width, s.height}
	s.rabbitQuadTree = NewQuadTree(boundary, QuadTreeCapacity)
	s.foxQuadTree = NewQuadTree(boundary, QuadTreeCapacity)
	for _, r := range s.rabbits {
		s.rabbitQuadTree.Insert(&Point{X: r.X, Y: r.Y, Data: r})
	}
	for _, f := range s.foxes {
		s.foxQuadTree.Insert(&Point{X: f.X, Y: f.Y, Data: f})
	}
}

func (s *Simulation) updateGrass() {
	for i := 0; i < int(s.width*s.height*s.grassGrowthRate/100); i++ {
		x, y := rand.Intn(int(s.width)), rand.Intn(int(s.height))
		idx := x + y*int(s.width)
		s.grass[idx] += 0.5
		if s.grass[idx] > s.maxGrassAmount {
			s.grass[idx] = s.maxGrassAmount
		}
	}
}

func (s *Simulation) updateFoxes() {
	newFoxes := []*Fox{}
	for i := len(s.foxes) - 1; i >= 0; i-- {
		f := s.foxes[i]
		f.Energy -= EnergyLossPerTick
		if f.Cooldown > 0 {
			f.Cooldown--
		}
		if f.Energy <= 0 {
			s.foxes = append(s.foxes[:i], s.foxes[i+1:]...)
			continue
		}

		visionRange := Boundary{f.X - AnimalVisionRadius, f.Y - AnimalVisionRadius, AnimalVisionRadius * 2, AnimalVisionRadius * 2}
		nearbyRabbits := s.rabbitQuadTree.Query(visionRange)
		if len(nearbyRabbits) > 0 {
			closestRabbit := nearbyRabbits[0].Data.(*Rabbit)
			minDist := math.Hypot(f.X-closestRabbit.X, f.Y-closestRabbit.Y)
			for _, p := range nearbyRabbits[1:] {
				dist := math.Hypot(f.X-p.X, f.Y-p.Y)
				if dist < minDist {
					minDist, closestRabbit = dist, p.Data.(*Rabbit)
				}
			}
			s.moveTowards(f, closestRabbit.X, closestRabbit.Y, 1.2)
			if minDist < 5.0 {
				f.Energy += FoxEnergyFromRabbit
				for j, r := range s.rabbits {
					if r.ID == closestRabbit.ID {
						s.rabbits = append(s.rabbits[:j], s.rabbits[j+1:]...)
						break
					}
				}
			}
		} else {
			s.moveRandomly(f, 1.0)
		}

		if f.Energy > MinReproductionEnergy && f.Cooldown == 0 {
			nearbyFoxes := s.foxQuadTree.Query(visionRange)
			for _, p := range nearbyFoxes {
				partner := p.Data.(*Fox)
				if partner.ID != f.ID && partner.Energy > MinReproductionEnergy && partner.Cooldown == 0 {
					f.Energy -= ReproductionEnergyCost
					partner.Energy -= ReproductionEnergyCost
					f.Cooldown = s.ReproductionCooldown
					partner.Cooldown = s.ReproductionCooldown
					newFoxes = append(newFoxes, &Fox{ID: s.nextAnimalID, X: f.X, Y: f.Y, Energy: ReproductionEnergyCost * 2, Cooldown: s.ReproductionCooldown})
					s.nextAnimalID++
					break
				}
			}
		}
	}
	s.foxes = append(s.foxes, newFoxes...)
}

func (s *Simulation) updateRabbits() {
	newRabbits := []*Rabbit{}
	for i := len(s.rabbits) - 1; i >= 0; i-- {
		r := s.rabbits[i]
		r.Energy -= EnergyLossPerTick
		if r.Cooldown > 0 {
			r.Cooldown--
		}
		if r.Energy <= 0 {
			s.rabbits = append(s.rabbits[:i], s.rabbits[i+1:]...)
			continue
		}

		grassX, grassY := int(r.X), int(r.Y)
		idx := grassX + grassY*int(s.width)
		if s.grass[idx] > 0.1 {
			eaten := math.Min(s.grass[idx], 1.0)
			s.grass[idx] -= eaten
			r.Energy += eaten * RabbitEnergyFromGrass
		} else {
			s.moveRandomly(r, 1.0)
		}

		if r.Energy > MinReproductionEnergy && r.Cooldown == 0 {
			visionRange := Boundary{r.X - AnimalVisionRadius/2, r.Y - AnimalVisionRadius/2, AnimalVisionRadius, AnimalVisionRadius}
			nearbyRabbits := s.rabbitQuadTree.Query(visionRange)
			for _, p := range nearbyRabbits {
				partner := p.Data.(*Rabbit)
				if partner.ID != r.ID && partner.Energy > MinReproductionEnergy && partner.Cooldown == 0 {
					r.Energy -= ReproductionEnergyCost
					partner.Energy -= ReproductionEnergyCost
					r.Cooldown = s.ReproductionCooldown
					partner.Cooldown = s.ReproductionCooldown
					newRabbits = append(newRabbits, &Rabbit{ID: s.nextAnimalID, X: r.X, Y: r.Y, Energy: ReproductionEnergyCost * 2, Cooldown: s.ReproductionCooldown})
					s.nextAnimalID++
					break
				}
			}
		}
	}
	s.rabbits = append(s.rabbits, newRabbits...)
}

func (s *Simulation) moveTowards(animal interface{}, targetX, targetY, speed float64) {
	var x, y *float64
	switch a := animal.(type) {
	case *Fox:
		x, y = &a.X, &a.Y
	case *Rabbit:
		x, y = &a.X, &a.Y
	}
	dx, dy := targetX-*x, targetY-*y
	dist := math.Sqrt(dx*dx + dy*dy)
	if dist > 0 {
		*x += (dx / dist) * speed
		*y += (dy / dist) * speed
	}
	if *x < 0 {
		*x = 0
	}
	if *x >= s.width {
		*x = s.width - 1
	}
	if *y < 0 {
		*y = 0
	}
	if *y >= s.height {
		*y = s.height - 1
	}
}

func (s *Simulation) moveRandomly(animal interface{}, speed float64) {
	angle := rand.Float64() * 2 * math.Pi
	var x, y *float64
	switch a := animal.(type) {
	case *Fox:
		x, y = &a.X, &a.Y
	case *Rabbit:
		x, y = &a.X, &a.Y
	}
	*x += math.Cos(angle) * speed
	*y += math.Sin(angle) * speed
	if *x < 0 {
		*x = 0
	}
	if *x >= s.width {
		*x = s.width - 1
	}
	if *y < 0 {
		*y = 0
	}
	if *y >= s.height {
		*y = s.height - 1
	}
}

func (s *Simulation) recordStats() {
	grassAmount := 0.0
	for _, amount := range s.grass {
		grassAmount += amount
	}
	normalizedGrass := grassAmount / (s.maxGrassAmount * 10)
	stats := [3]float64{normalizedGrass, float64(len(s.rabbits)), float64(len(s.foxes))}
	s.statsHistory = append(s.statsHistory, stats)
	if len(s.statsHistory) > SimWidth {
		s.statsHistory = s.statsHistory[1:]
	}
}

type TextInput struct {
	Rect       image.Rectangle
	text       string
	isActive   bool
	cursorTick int
	OnEnter    func(text string)
}

func NewTextInput(rect image.Rectangle, initialText string, onEnter func(string)) *TextInput {
	return &TextInput{
		Rect:    rect,
		text:    initialText,
		OnEnter: onEnter,
	}
}

func (t *TextInput) Update() {
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		t.isActive = image.Pt(ebiten.CursorPosition()).In(t.Rect)
	}
	if !t.isActive {
		t.cursorTick = 0
		return
	}
	t.cursorTick++
	t.text += string(ebiten.InputChars())
	if inpututil.IsKeyJustPressed(ebiten.KeyBackspace) && len(t.text) > 0 {
		t.text = t.text[:len(t.text)-1]
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) {
		t.isActive = false
		if t.OnEnter != nil {
			t.OnEnter(t.text)
		}
	}
}

func (t *TextInput) Draw(screen *ebiten.Image) {
	ebitenutil.DrawRect(screen, float64(t.Rect.Min.X), float64(t.Rect.Min.Y), float64(t.Rect.Dx()), float64(t.Rect.Dy()), color.RGBA{50, 50, 50, 255})
	var borderColor color.Color = color.Gray{100}
	if t.isActive {
		borderColor = color.White
	}
	ebitenutil.DrawLine(screen, float64(t.Rect.Min.X), float64(t.Rect.Min.Y), float64(t.Rect.Max.X), float64(t.Rect.Min.Y), borderColor)
	ebitenutil.DrawLine(screen, float64(t.Rect.Min.X), float64(t.Rect.Max.Y), float64(t.Rect.Max.X), float64(t.Rect.Max.Y), borderColor)
	ebitenutil.DrawLine(screen, float64(t.Rect.Min.X), float64(t.Rect.Min.Y), float64(t.Rect.Min.X), float64(t.Rect.Max.Y), borderColor)
	ebitenutil.DrawLine(screen, float64(t.Rect.Max.X), float64(t.Rect.Min.Y), float64(t.Rect.Max.X), float64(t.Rect.Max.Y), borderColor)
	displayText := t.text
	if t.isActive && (t.cursorTick/30)%2 == 0 {
		displayText += "|"
	}
	ebitenutil.DebugPrintAt(screen, displayText, t.Rect.Min.X+5, t.Rect.Min.Y+(t.Rect.Dy()/2)-4)
}

type Button struct {
	Rect    image.Rectangle
	Text    string
	OnClick func()
}

func (b *Button) Update() {
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		if image.Pt(ebiten.CursorPosition()).In(b.Rect) {
			b.OnClick()
		}
	}
}

func (b *Button) Draw(screen *ebiten.Image) {
	bgColor := color.RGBA{50, 50, 50, 255}
	if image.Pt(ebiten.CursorPosition()).In(b.Rect) {
		bgColor = color.RGBA{80, 80, 80, 255}
	}
	ebitenutil.DrawRect(screen, float64(b.Rect.Min.X), float64(b.Rect.Min.Y), float64(b.Rect.Dx()), float64(b.Rect.Dy()), bgColor)
	textX := b.Rect.Min.X + (b.Rect.Dx()-len(b.Text)*6)/2
	textY := b.Rect.Min.Y + (b.Rect.Dy() / 2) - 4
	ebitenutil.DebugPrintAt(screen, b.Text, textX, textY)
}

type Game struct {
	sim           *Simulation
	buttons       []*Button
	whitePixel    *ebiten.Image
	rabbitsInput  *TextInput
	foxesInput    *TextInput
	grassInput    *TextInput
	cooldownInput *TextInput
}

func NewGame() *Game {
	g := &Game{
		sim:        NewSimulation(SimWidth, SimHeight),
		whitePixel: ebiten.NewImage(1, 1),
	}
	g.whitePixel.Fill(color.White)
	g.initUI()
	return g
}

func (g *Game) initUI() {
	uiX := SimWidth + 10
	uiWidth := ScreenWidth - SimWidth - 20
	inputX := uiX + 110
	inputWidth := 75

	g.buttons = append(g.buttons, &Button{
		Rect: image.Rect(uiX, ScreenHeight-50, uiX+uiWidth, ScreenHeight-20),
		Text: "Reset",
		OnClick: func() {
			if val, err := strconv.Atoi(g.rabbitsInput.text); err == nil && val >= 0 {
				g.sim.initialRabbits = val
			}
			if val, err := strconv.Atoi(g.foxesInput.text); err == nil && val >= 0 {
				g.sim.initialFoxes = val
			}
			if val, err := strconv.ParseFloat(g.grassInput.text, 64); err == nil && val >= 0 {
				g.sim.grassGrowthRate = val
			}
			if val, err := strconv.Atoi(g.cooldownInput.text); err == nil && val >= 0 {
				g.sim.ReproductionCooldown = val
			}

			g.rabbitsInput.text = strconv.Itoa(g.sim.initialRabbits)
			g.foxesInput.text = strconv.Itoa(g.sim.initialFoxes)
			g.grassInput.text = fmt.Sprintf("%.2f", g.sim.grassGrowthRate)
			g.cooldownInput.text = strconv.Itoa(g.sim.ReproductionCooldown)

			g.sim.running = false
			g.sim.Reset()
		},
	})

	g.buttons = append(g.buttons, &Button{
		Rect: image.Rect(uiX, ScreenHeight-90, uiX+uiWidth, ScreenHeight-60),
		Text: "Start/Stop",
		OnClick: func() {
			g.sim.running = !g.sim.running
		},
	})

	g.rabbitsInput = NewTextInput(
		image.Rect(inputX, 40, inputX+inputWidth, 60),
		strconv.Itoa(g.sim.initialRabbits),
		nil,
	)

	g.foxesInput = NewTextInput(
		image.Rect(inputX, 70, inputX+inputWidth, 90),
		strconv.Itoa(g.sim.initialFoxes),
		nil,
	)

	g.grassInput = NewTextInput(
		image.Rect(inputX, 100, inputX+inputWidth, 120),
		fmt.Sprintf("%.2f", g.sim.grassGrowthRate),
		nil,
	)

	g.cooldownInput = NewTextInput(
		image.Rect(inputX, 130, inputX+inputWidth, 150),
		strconv.Itoa(g.sim.ReproductionCooldown),
		nil,
	)
}

func (g *Game) Update() error {
	for _, b := range g.buttons {
		b.Update()
	}
	g.rabbitsInput.Update()
	g.foxesInput.Update()
	g.grassInput.Update()
	g.cooldownInput.Update()
	g.sim.Update()
	return nil
}

func (g *Game) Draw(screen *ebiten.Image) {
	screen.Fill(color.Black)
	ebitenutil.DrawRect(screen, 0, 0, SimWidth, SimHeight, color.NRGBA{20, 20, 20, 255})
	ebitenutil.DrawRect(screen, 0, SimHeight, SimWidth, ScreenHeight-SimHeight, color.NRGBA{10, 10, 10, 255})
	ebitenutil.DrawRect(screen, SimWidth, 0, ScreenWidth-SimWidth, ScreenHeight, color.NRGBA{38, 38, 18, 180})
	g.drawSimulation(screen)
	g.drawChart(screen)
	g.drawUI(screen)
}

func (g *Game) drawSimulation(screen *ebiten.Image) {
	opts := &ebiten.DrawImageOptions{}
	simWidth := int(g.sim.width)
	for i, grassAmount := range g.sim.grass {
		if grassAmount > 0 {
			x := float64(i % simWidth)
			y := float64(i / simWidth)
			opts.GeoM.Reset()
			opts.GeoM.Translate(x, y)
			opts.ColorM.Reset()
			opts.ColorM.Scale(0, grassAmount/g.sim.maxGrassAmount, 0, 0.5)
			screen.DrawImage(g.whitePixel, opts)
		}
	}

	opts.ColorM.Reset()
	for _, r := range g.sim.rabbits {
		opts.GeoM.Reset()
		opts.GeoM.Scale(3, 3)
		opts.GeoM.Translate(r.X-1, r.Y-1)
		screen.DrawImage(g.whitePixel, opts)
	}
	opts.ColorM.Reset()
	opts.ColorM.Scale(1, 0.65, 0, 1)
	for _, f := range g.sim.foxes {
		opts.GeoM.Reset()
		opts.GeoM.Scale(4, 4)
		opts.GeoM.Translate(f.X-2, f.Y-2)
		screen.DrawImage(g.whitePixel, opts)
	}
}

func (g *Game) drawChart(screen *ebiten.Image) {
	chartRect := image.Rect(0, SimHeight, SimWidth, ScreenHeight)
	legendY := chartRect.Min.Y + 10
	ebitenutil.DebugPrintAt(screen, "Wykres Populacji", 10, legendY)
	ebitenutil.DrawRect(screen, 150, float64(legendY+2), 10, 10, color.NRGBA{255, 165, 0, 255})
	ebitenutil.DebugPrintAt(screen, "Lisy", 165, legendY)
	ebitenutil.DrawRect(screen, 220, float64(legendY+2), 10, 10, color.Gray{200})
	ebitenutil.DebugPrintAt(screen, "Króliki", 235, legendY)
	ebitenutil.DrawRect(screen, 310, float64(legendY+2), 10, 10, color.NRGBA{0, 150, 0, 255})
	ebitenutil.DebugPrintAt(screen, "Trawa", 325, legendY)
	history := g.sim.statsHistory
	if len(history) < 2 {
		return
	}
	maxVal := 1.0
	for _, stats := range history {
		if stats[0] > maxVal {
			maxVal = stats[0]
		}
		if stats[1] > maxVal {
			maxVal = stats[1]
		}
		if stats[2] > maxVal {
			maxVal = stats[2]
		}
	}
	chartHeight := float64(chartRect.Dy())
	drawStatLine := func(statIndex int, c color.Color) {
		for i := 0; i < len(history)-1; i++ {
			x1 := float64(i)
			y1 := float64(chartRect.Min.Y) + chartHeight - (history[i][statIndex] * chartHeight / maxVal)
			x2 := float64(i + 1)
			y2 := float64(chartRect.Min.Y) + chartHeight - (history[i+1][statIndex] * chartHeight / maxVal)
			ebitenutil.DrawLine(screen, x1, y1, x2, y2, c)
		}
	}
	drawStatLine(0, color.NRGBA{0, 150, 0, 255})
	drawStatLine(1, color.Gray{200})
	drawStatLine(2, color.NRGBA{255, 165, 0, 255})
}

func (g *Game) drawUI(screen *ebiten.Image) {
	uiX := SimWidth + 10
	ebitenutil.DebugPrintAt(screen, "Ustawienia", uiX, 10)
	ebitenutil.DebugPrintAt(screen, "Króliki:", uiX, 45)
	ebitenutil.DebugPrintAt(screen, "Lisy:", uiX, 75)
	ebitenutil.DebugPrintAt(screen, "Wzrost trawy:", uiX, 105)
	ebitenutil.DebugPrintAt(screen, "Cooldown repro:", uiX, 135)

	if g.sim.running {
		ebitenutil.DebugPrintAt(screen, "Status: Uruchomiono", uiX, ScreenHeight-115)
	} else {
		ebitenutil.DebugPrintAt(screen, "Status: Zatrzymano", uiX, ScreenHeight-115)
	}
	for _, b := range g.buttons {
		b.Draw(screen)
	}
	g.rabbitsInput.Draw(screen)
	g.foxesInput.Draw(screen)
	g.grassInput.Draw(screen)
	g.cooldownInput.Draw(screen)
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return ScreenWidth, ScreenHeight
}

func main() {
	rand.Seed(time.Now().UnixNano())

	rabbits := flag.Int("rabbits", DefaultInitialRabbits, "Initial number of rabbits")
	foxes := flag.Int("foxes", DefaultInitialFoxes, "Initial number of foxes")
	grassRate := flag.Float64("grass", DefaultGrassGrowthRate, "Grass growth rate")
	cooldown := flag.Int("cooldown", DefaultReproductionCooldown, "Reproduction cooldown in ticks")
	flag.Parse()

	ebiten.SetWindowSize(ScreenWidth, ScreenHeight)
	ebiten.SetWindowTitle("Lisy i króliki")

	game := NewGame()

	game.sim.initialRabbits = *rabbits
	game.sim.initialFoxes = *foxes
	game.sim.grassGrowthRate = *grassRate
	game.sim.ReproductionCooldown = *cooldown

	game.rabbitsInput.text = strconv.Itoa(*rabbits)
	game.foxesInput.text = strconv.Itoa(*foxes)
	game.grassInput.text = fmt.Sprintf("%.2f", *grassRate)
	game.cooldownInput.text = strconv.Itoa(*cooldown)

	game.sim.Reset()

	if err := ebiten.RunGame(game); err != nil {
		log.Fatal(err)
	}
}
