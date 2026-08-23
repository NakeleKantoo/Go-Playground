package main

import (
	"fmt"
	"math/rand"
	"regexp"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type Item struct {
	ID          string
	Name        string
	Quantity    int
	Description string
	Execute     func(*Game)
}

type Action struct {
	ID          string
	Name        string
	Description string
	Cooldown    time.Duration
	LastUsed    time.Time
	Execute     func(*Game)
}

type LogEntry struct {
	Time    time.Time
	Message string
}

type ActionItem struct {
	action *Action
}

func (a ActionItem) Title() string {
	if remaining := a.action.remainingCooldown(); remaining > 0 {
		return fmt.Sprintf("%s (cooldown %s)", a.action.Name, remaining.Round(time.Second))
	}
	return a.action.Name
}
func (a ActionItem) Description() string { return a.action.Description }
func (a ActionItem) FilterValue() string { return a.action.Name }

type InventoryItem struct {
	item Item
}

func (i InventoryItem) Title() string       { return fmt.Sprintf("%s x%d", i.item.Name, i.item.Quantity) }
func (i InventoryItem) Description() string { return i.item.Description }
func (i InventoryItem) FilterValue() string { return i.item.Name }

type Player struct {
	health int16
	atk    int16
}

type Game struct {
	actions       []Action
	inventory     []Item
	log           []LogEntry
	actionsList   list.Model
	inventoryList list.Model
	searchInput   textinput.Model
	searchMode    bool
	logViewport   viewport.Model
	width         int
	height        int
	player        Player
}

func (a *Action) remainingCooldown() time.Duration {
	if a.Cooldown == 0 || a.LastUsed.IsZero() {
		return 0
	}
	elapsed := time.Since(a.LastUsed)
	if elapsed >= a.Cooldown {
		return 0
	}
	return a.Cooldown - elapsed
}

func NewGame() *Game {
	g := &Game{
		inventory: []Item{
			{ID: "potion", Name: "Potion", Quantity: 3, Description: "Restores health.", Execute: func(g *Game) {
				g.addLog("fuuuckk")
			}},
			{ID: "sword", Name: "Sword", Quantity: 1, Description: "A sharp blade."},
			{ID: "gold", Name: "Gold", Quantity: 0, Description: "Currency."},
		},
		log: []LogEntry{},
	}

	g.actions = []Action{
		{
			ID: "work", Name: "Work", Description: "Earn 10 gold.", Cooldown: 5 * time.Second,
			Execute: func(g *Game) {
				g.addItem("gold", 10)
				g.addLog("You worked and earned 10 gold.")
			},
		},
		{
			ID: "explore", Name: "Explore", Description: "Search for items.", Cooldown: 8 * time.Second,
			Execute: func(g *Game) {
				if rand.Intn(100) < 70 {
					g.addItem("potion", 1)
					g.addLog("You found a potion.")
				} else {
					g.addLog("You explored but found nothing.")
				}
			},
		},
		{
			ID: "rest", Name: "Rest", Description: "Recover energy.", Cooldown: 3 * time.Second,
			Execute: func(g *Game) {
				g.addLog("You rested and recovered energy.")
			},
		},
	}

	actionItems := make([]list.Item, len(g.actions))
	for i := range g.actions {
		actionItems[i] = ActionItem{action: &g.actions[i]}
	}
	g.actionsList = list.New(actionItems, list.NewDefaultDelegate(), 0, 0)
	g.actionsList.SetShowTitle(true)
	g.actionsList.Title = "Ações"
	g.actionsList.SetShowStatusBar(false)
	g.actionsList.SetShowHelp(false)
	g.actionsList.SetFilteringEnabled(false)

	invItems := make([]list.Item, len(g.inventory))
	for i := range g.inventory {
		invItems[i] = InventoryItem{item: g.inventory[i]}
	}
	g.inventoryList = list.New(invItems, list.NewDefaultDelegate(), 0, 0)
	g.inventoryList.SetShowTitle(true)
	g.inventoryList.Title = "Inventário"
	g.inventoryList.SetShowStatusBar(false)
	g.inventoryList.SetShowHelp(false)
	g.inventoryList.SetFilteringEnabled(false)

	g.searchInput = textinput.New()
	g.searchInput.Placeholder = "Pesquisar..."
	g.searchInput.Prompt = "> "

	g.logViewport = viewport.New(0, 0)
	g.updateLogView()

	return g
}

func (g *Game) Init() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

type tickMsg time.Time

func (g *Game) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		g.width = msg.Width
		g.height = msg.Height
		g.resize()
		return g, nil

	case tickMsg:
		g.updateActionsList()
		return g, tea.Tick(time.Second, func(t time.Time) tea.Msg {
			return tickMsg(t)
		})

	case tea.KeyMsg:
		if g.searchMode {
			switch msg.String() {
			case "esc":
				if g.searchMode {
					g.searchMode = false
					g.searchInput.Blur()
					g.searchInput.SetValue("")
					g.updateInventoryList("")
					g.inventoryList.SetHeight(g.inventoryList.Height() + 1)
				}
				return g, nil
			case "enter":
				var newList []Item
				pattern := "(?i)" + regexp.QuoteMeta(g.searchInput.Value())
				for _, item := range g.inventory {
					if test, _ := regexp.MatchString(pattern, item.Name); test {
						newList = append(newList, item)
					}
				}
				newList[0].Execute(g)
				return g, nil
			default:
				var cmd tea.Cmd
				g.searchInput, cmd = g.searchInput.Update(msg)
				g.updateInventoryList(g.searchInput.Value())
				return g, cmd
			}
		}

		switch msg.String() {
		case "q", "ctrl+c":
			return g, tea.Quit
		case "/":
			g.searchMode = true
			g.searchInput.Focus()
			g.searchInput.SetValue("")
			g.inventoryList.SetHeight(g.inventoryList.Height() - 1)
			return g, nil
		case "enter":
			idx := g.actionsList.Index()
			if idx >= 0 && idx < len(g.actions) {
				action := &g.actions[idx]
				if rem := action.remainingCooldown(); rem > 0 {
					g.addLog(fmt.Sprintf("%s is on cooldown (%s remaining).", action.Name, rem.Round(time.Second)))
				} else {
					action.LastUsed = time.Now()
					action.Execute(g)
					g.updateActionsList()
					g.updateInventoryList(g.searchInput.Value())
				}
			}
			return g, nil
		}
		var cmd tea.Cmd
		g.actionsList, cmd = g.actionsList.Update(msg)
		return g, cmd
	}
	return g, nil
}

func (g *Game) View() string {
	if g.width == 0 || g.height == 0 {
		return "Initializing..."
	}

	headerHeight := 3
	logHeight := minInt(10, g.height/4)

	// Make sure the three sections actually fit.
	if headerHeight+logHeight >= g.height {
		logHeight = g.height - headerHeight - 1
	}

	mainHeight := g.height - headerHeight - logHeight

	leftWidth := g.width / 2
	rightWidth := g.width - leftWidth

	header := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		Align(lipgloss.Center).
		Width(g.width - 2).
		Height(headerHeight - 2).
		Render("GAME")

	leftPanel := panelStyle.Copy().
		Width(leftWidth - 2).
		Height(mainHeight - 2).
		Render(g.actionsList.View())

	invContent := g.inventoryList.View()

	if g.searchMode {
		invContent = invContent + "\n" + g.searchInput.View()
	}

	rightPanel := panelStyle.Copy().
		Width(rightWidth - 2).
		Height(mainHeight - 2).
		Render(invContent)

	logPanel := panelStyle.Copy().
		Width(g.width - 2).
		Height(logHeight - 2).
		Render(g.logViewport.View())

	mainRow := lipgloss.JoinHorizontal(
		lipgloss.Top,
		leftPanel,
		rightPanel,
	)

	return lipgloss.JoinVertical(
		lipgloss.Left,
		header,
		mainRow,
		logPanel,
	)
}

func (g *Game) resize() {
	headerHeight := 3
	logHeight := minInt(10, g.height/4)

	if headerHeight+logHeight >= g.height {
		logHeight = g.height - headerHeight - 1
	}

	mainHeight := g.height - headerHeight - logHeight

	leftWidth := g.width / 2
	rightWidth := g.width - leftWidth

	g.actionsList.SetWidth(leftWidth - 2)
	g.actionsList.SetHeight(mainHeight - 2)

	if g.searchMode {
		g.inventoryList.SetWidth(rightWidth - 2)
		g.inventoryList.SetHeight(mainHeight - 1)
	} else {
		g.inventoryList.SetWidth(rightWidth - 2)
		g.inventoryList.SetHeight(mainHeight - 2)
	}

	g.logViewport.Width = g.width - 2
	g.logViewport.Height = logHeight - 2
}
func (g *Game) addItem(id string, qty int) {
	for i := range g.inventory {
		if g.inventory[i].ID == id {
			g.inventory[i].Quantity += qty
			return
		}
	}
	g.inventory = append(g.inventory, Item{ID: id, Name: id, Quantity: qty})
}

func (g *Game) addLog(msg string) {
	g.log = append(g.log, LogEntry{Time: time.Now(), Message: msg})
	g.updateLogView()
}

func (g *Game) updateLogView() {
	var sb strings.Builder
	for _, entry := range g.log {
		sb.WriteString(entry.Time.Format("15:04:05"))
		sb.WriteString(" ")
		sb.WriteString(entry.Message)
		sb.WriteString("\n")
	}
	g.logViewport.SetContent(sb.String())
	g.logViewport.GotoBottom()
}

func (g *Game) updateActionsList() {
	items := make([]list.Item, len(g.actions))
	for i := range g.actions {
		items[i] = ActionItem{action: &g.actions[i]}
	}
	cur := g.actionsList.Index()
	g.actionsList.SetItems(items)
	if cur >= len(items) {
		cur = len(items) - 1
	}
	if cur >= 0 {
		g.actionsList.Select(cur)
	}
}

func (g *Game) updateInventoryList(filter string) {
	items := make([]list.Item, 0)
	lowerFilter := strings.ToLower(filter)
	for _, item := range g.inventory {
		if filter == "" ||
			strings.Contains(strings.ToLower(item.Name), lowerFilter) ||
			strings.Contains(strings.ToLower(item.Description), lowerFilter) {
			items = append(items, InventoryItem{item: item})
		}
	}
	g.inventoryList.SetItems(items)
}

var panelStyle = lipgloss.NewStyle().
	Border(lipgloss.RoundedBorder()).
	Padding(0, 0)

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func main() {
	p := tea.NewProgram(NewGame(), tea.WithAltScreen())
	p.Run()
}
