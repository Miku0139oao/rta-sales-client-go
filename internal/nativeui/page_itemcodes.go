package nativeui

import (
	"fmt"
	"strings"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/egoist/mygo/ui"
)

func (s *State) renderItemCodesPage(c *ui.Context, p *palette) {
	ui.Column(c).Fill().Padding(24, 28, 24, 28).Gap(16).Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			countPill(c, p, fmt.Sprintf("%d %s", len(s.manGroups), s.tr("個群組", "groups")), false)
			ui.Spacer(c)
			if softButton(c, p, s.tr("匯入 JSON", "Import JSON"), iconUpload, s.manBusy).Clicked() {
				s.importManCodes()
			}
			if softButton(c, p, s.tr("匯出 JSON", "Export JSON"), iconDownload, s.manBusy).Clicked() {
				s.exportManCodes()
			}
			if primaryButton(c, p, s.tr("新增群組", "New group"), iconPlus, s.manBusy).Clicked() {
				s.manSelectedID = ""
				s.manEditName = ""
				s.manEditRaw = ""
				s.manErr = ""
				s.manMsg = ""
			}
		})

		if s.manErr != "" {
			noticeBannerTone(c, p, p.bad, iconAlert, s.manErr)
		}
		if s.manMsg != "" {
			noticeBannerTone(c, p, p.good, iconCheck, s.manMsg)
		}

		ui.Row(c).Grow(1).MinHeight(0).FillWidth().Gap(18).AlignItems(ui.Stretch).Children(func() {
			// Left groups list card
			surfaceCard(c, p).Width(280).FillHeight().Padding(16, 14, 14, 14).Gap(12).Shrink(0).Children(func() {
				ui.Row(c).FillWidth().PaddingX(6).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
					ui.Text(c, s.tr("群組清單", "Groups")).FontSize(14.5).Bold().TextColor(p.ink)
					countPill(c, p, fmt.Sprint(len(s.manGroups)), false)
				})
				ui.Box(c).FillWidth().Height(1).Background(p.line)
				ui.Scroll(c).Grow(1).FillWidth().Children(func() {
					ui.Column(c).FillWidth().Gap(4).Children(func() {
						if len(s.manGroups) == 0 {
							ui.Column(c).FillWidth().Padding(24, 12, 24, 12).Center().Gap(6).Children(func() {
								ui.Icon(c, iconItemCode).Size(22, 22).TextColor(p.muted.Alpha(0.7))
								ui.Text(c, s.tr("尚無群組", "No groups")).FontSize(13.5).TextColor(p.muted)
							})
							return
						}
						for _, g := range s.manGroups {
							grp := g
							if groupListItem(c, p, "grp-"+grp.ID, grp.Name, len(grp.Codes), grp.ID == s.manSelectedID).Clicked() {
								s.selectManGroup(grp)
							}
						}
					})
				})
			})

			// Right editor card
			surfaceCard(c, p).Grow(1).MinWidth(0).FillHeight().Padding(20, 24, 18, 24).Gap(14).Children(func() {
				title := s.tr("新增群組", "Create group")
				if s.manSelectedID != "" {
					title = s.tr("編輯群組", "Edit group")
				}
				codeCount := 0
				for _, tok := range strings.FieldsFunc(s.manEditRaw, func(r rune) bool {
					return r == '\n' || r == '\r' || r == ',' || r == ' ' || r == '\t' || r == ';'
				}) {
					if strings.TrimSpace(tok) != "" {
						codeCount++
					}
				}
				cardHeader(c, p, title, "", func() {
					if codeCount > 0 {
						countPill(c, p, fmt.Sprintf("%d %s", codeCount, s.tr("筆貨號", "codes")), true)
					}
				})

				ui.Column(c).FillWidth().Gap(6).Children(func() {
					ui.Text(c, s.tr("群組名稱", "Group name")).FontSize(13).FontWeight(500).TextColor(p.body)
					ui.TextInput(c.Key("man-name"), &s.manEditName).Placeholder(s.tr("例如：主力商品", "e.g. Core items")).FillWidth()
				})

				ui.Column(c).Grow(1).MinHeight(0).FillWidth().Gap(6).Children(func() {
					ui.Text(c, s.tr("貨號清單（每行一筆，或以逗號分隔）", "Item codes (one per line or comma-separated)")).FontSize(13).FontWeight(500).TextColor(p.body)
					ui.TextArea(c.Key("man-raw"), &s.manEditRaw).Grow(1).FillWidth()
				})

				ui.Box(c).FillWidth().Height(1).Background(p.line)
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					if s.manSelectedID != "" {
						if dangerButton(c, p, s.tr("刪除群組", "Delete group"), iconTrash, s.manBusy).Clicked() {
							s.manDeleteConfirm = true
						}
					}
					ui.Spacer(c)
					if primaryButton(c, p, s.tr("儲存群組", "Save group"), iconCheck, s.manBusy).Clicked() {
						s.saveManGroup()
					}
				})
			})
		})
	})
}

func (s *State) renderManDeleteDialog(c *ui.Context) {
	if !s.manDeleteConfirm {
		return
	}
	btn := ui.AlertDialog(c, &s.manDeleteConfirm,
		s.tr("刪除貨號群組？", "Delete item code group?"),
		s.manEditName,
		s.tr("取消", "Cancel"),
		s.tr("刪除", "Delete"),
	)
	if btn == 1 {
		s.deleteManGroup(s.manSelectedID)
	}
}

func (s *State) selectManGroup(g desktop.ManCodeGroup) {
	s.manSelectedID = g.ID
	s.manEditName = g.Name
	s.manEditRaw = strings.Join(g.Codes, "\n")
	s.manErr = ""
	s.manMsg = ""
}

func (s *State) saveManGroup() {
	req := desktop.SaveManCodeGroupRequest{
		ID:   s.manSelectedID,
		Name: strings.TrimSpace(s.manEditName),
		Raw:  s.manEditRaw,
	}
	s.manBusy = true
	s.manErr = ""
	s.runAsync(func() {
		saved, err := s.app.SaveManCodeGroup(req)
		groups, _ := s.app.ListManCodeGroups()
		s.update(func() {
			s.manBusy = false
			if err != nil {
				s.manErr = err.Error()
				return
			}
			s.manGroups = groups
			s.selectManGroup(saved)
			s.manMsg = s.tr("群組已儲存", "Group saved")
			s.toast(s.tr("群組已儲存", "Group saved"))
		})
	})
}

func (s *State) deleteManGroup(id string) {
	s.manBusy = true
	s.runAsync(func() {
		err := s.app.DeleteManCodeGroup(id)
		groups, _ := s.app.ListManCodeGroups()
		s.update(func() {
			s.manBusy = false
			if err != nil {
				s.manErr = err.Error()
				return
			}
			s.manGroups = groups
			s.manSelectedID = ""
			s.manEditName = ""
			s.manEditRaw = ""
			s.toast(s.tr("群組已刪除", "Group deleted"))
		})
	})
}

func (s *State) importManCodes() {
	s.manBusy = true
	s.manErr = ""
	s.runAsync(func() {
		res, err := s.app.ImportManCodeCatalog()
		groups, _ := s.app.ListManCodeGroups()
		s.update(func() {
			s.manBusy = false
			if err != nil {
				s.manErr = err.Error()
				return
			}
			if res.Cancelled {
				return
			}
			s.manGroups = groups
			s.manMsg = fmt.Sprintf("%s (%d)", s.tr("已匯入群組", "Imported groups"), len(res.Groups))
		})
	})
}

func (s *State) exportManCodes() {
	s.manBusy = true
	s.manErr = ""
	s.runAsync(func() {
		res, err := s.app.ExportManCodeCatalog()
		s.update(func() {
			s.manBusy = false
			if err != nil {
				s.manErr = err.Error()
				return
			}
			if res.Cancelled {
				return
			}
			s.manMsg = s.tr("已匯出：", "Exported: ") + res.Path
		})
	})
}
