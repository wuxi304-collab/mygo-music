package app

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"musme/internal/i18n"
	"musme/internal/music"
)

func (a *app) openQueueDrawer() {
	if a.pl.Current() == nil {
		return
	}
	a.queueOpen, a.queueShown = true, -1
}

func queueTrackKey(tr *music.Track) [2]string {
	return [2]string{tr.Source, tr.ID}
}

type queueButtonKey struct {
	track [2]string
}

// queueDrawerView is a native modal drawer over the single player queue.
func (a *app) queueDrawerView(c *ui.Context) {
	if !a.queueOpen {
		return
	}
	p := a.pal
	order, at := a.pl.PlayOrder()
	order = slices.Clone(order)
	type drawerRow struct {
		index int
		track music.Track
		key   [2]string
	}
	rows := make([]drawerRow, len(order))
	queue := a.pl.Queue()
	for row, index := range order {
		rows[row].index = -1
		if index >= 0 && index < len(queue) {
			rows[row] = drawerRow{index: index, track: *a.displayTrack(&queue[index]), key: queueTrackKey(&queue[index])}
		}
	}
	ui.DialogBase(c.Key("queue-drawer"), &a.queueOpen, func(backdrop, panel ui.Element) {
		w, _ := c.Size()
		backdrop.Background(ui.RGBA(0, 0, 0, 0.28))
		panel.Absolute().Right(12).Top(12).Bottom(12).Width(min(400, w-24)).Padding(18).Gap(14).
			Background(p.surface).Border(1, p.hairline).Radius(radiusHero).
			Shadow(0, 18, 48, -12, ui.RGBA(0, 0, 0, 0.32))
		if !a.reducedMotion(c) {
			animation := ui.Animation{Duration: motionDrawerDuration}
			panel.Transition(ui.ElementTransition{Animation: &animation, Enter: &ui.Motion{XPercent: 8, Opacity: 0}, Exit: &ui.Motion{XPercent: 5, Opacity: 0}})
		}
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, T("Queue")).FontSize(typeSection).FontWeight(weightBold)
				ui.Text(c, i18n.Songs(len(order))).FontSize(typeCaption).TextColor(p.muted)
			})
			if pillButton(c.Key("close-queue"), iconX, T("Close"), p.hover, p.text).Clicked() {
				a.queueOpen = false
			}
		})
		if at >= 0 && at != a.queueShown {
			if a.queueShown < 0 {
				a.queueDrawer.ScrollTo(at, ui.Center)
			} else {
				a.queueDrawer.ScrollIntoView(at)
			}
			a.queueShown = at
		}
		if len(order) == 0 {
			a.empty(c, T("The queue is empty."))
			return
		}
		a.queueDrawer.Key = func(row int) any {
			if row < 0 || row >= len(rows) || rows[row].index < 0 {
				return row
			}
			return rows[row].key
		}
		ui.List(c.Key("queue-drawer-list"), &a.queueDrawer, len(rows), func(row int) {
			if row < 0 || row >= len(rows) || rows[row].index < 0 {
				return
			}
			index := rows[row].index
			tr := &rows[row].track
			playing := row == at
			item := ui.ButtonBase(c.Key(queueButtonKey{queueTrackKey(tr)})).Height(trackRowH).PaddingX(8).Gap(11).Radius(radiusControl).AlignItems(ui.Center).FocusRing(false).Label(tr.Name).
				ContextMenu(a.queuedSongItems(tr, index, row))
			if playing {
				item.Background(p.accent.Alpha(0.12))
			} else if item.Hovered() {
				item.Background(p.hover)
			}
			if tr.Unavailable {
				item.Opacity(0.45)
			}
			item.Children(func() {
				if playing {
					ui.Box(c).Absolute().Left(1).Top(17).Size(3, 18).Radius(2).Background(p.accent)
				}
				a.cover(c, tr.Album.ImageURL, 84, 40, 6)
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, tr.Name).FontSize(typeBody).FontWeight(weightSemibold).SingleLine()
					ui.Text(c, tr.ArtistNames()).FontSize(typeCaption).TextColor(p.muted).SingleLine()
				})
				if playing {
					ui.Icon(c, iconVolume).Size(14, 14).TextColor(p.accent)
				}
			})
			if item.Clicked() && !playing && !tr.Unavailable {
				a.pl.Jump(index)
			}
		}).Grow(1).MinHeight(0).Gap(3)
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, T("Right-click a song for queue actions.")).FontSize(typeCaption).TextColor(p.muted).Grow(1).Shrink(1)
			clear := pillButton(c.Key("clear-upcoming"), iconTrash, T("Clear Upcoming"), p.hover, p.text)
			if at < 0 || at+1 >= len(order) {
				clear.Disabled(true).Opacity(0.45)
			}
			if clear.Clicked() && a.pl.ClearUpcoming() {
				a.toast = T("Upcoming queue cleared")
			}
		})
	})
}

func (a *app) queuedSongItems(tr *music.Track, index, row int) func(*ui.Menu) {
	return func(m *ui.Menu) {
		a.songItems(tr, "")(m)
		m.Separator()
		_, at := a.pl.PlayOrder()
		if row == at {
			m.Item(T("The playing track stays in the queue")).Disabled(true)
			return
		}
		if m.Item(T("Remove from Queue")).Chosen() {
			if a.pl.RemoveFromQueue(index) {
				a.toast = T("Removed from queue")
			}
		}
		order, _ := a.pl.PlayOrder()
		if row > 0 && row-1 != at && m.Item(T("Move Up in Queue")).Chosen() {
			a.pl.MoveInQueue(row, row-1)
		}
		if row+1 < len(order) && row+1 != at && m.Item(T("Move Down in Queue")).Chosen() {
			a.pl.MoveInQueue(row, row+1)
		}
	}
}
