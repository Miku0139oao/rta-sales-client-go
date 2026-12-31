package nativeui

import (
	"fmt"
	"strings"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/egoist/mygo/ui"
)

func (s *State) renderItemCodesPage(c *ui.Context, theme *ui.Theme) {
	ui.Column(c).Fill().Padding(16).Gap(12).Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, s.tr("貨號群組管理", "Item Code Groups")).FontSize(18).Bold()
				ui.Text(c, s.tr("管理用於銷售分析重點追蹤的商品貨號群組。", "Manage item-code prefix groups for focused sales analysis.")).FontSize(12).TextColor(theme.TextMuted)
			})
			ui.Spacer(c)
			if ui.Button(c, s.tr("匯入 JSON", "Import JSON")).Disabled(s.manBusy).Clicked() {
				s.importManCodes()
			}
			if ui.Button(c, s.tr("匯出 JSON", "Export JSON")).Disabled(s.manBusy).Clicked() {
				s.exportManCodes()
			}
			if ui.PrimaryButton(c, s.tr("新增群組", "New group")).Disabled(s.manBusy).Clicked() {
				s.manSelectedID = ""
				s.manEditName = ""
				s.manEditRaw = ""
				s.manErr = ""
				s.manMsg = ""
			}
		})

		if s.manErr != "" {
			noticeBanner(c, theme, theme.Danger, s.manErr)
		}
		if s.manMsg != "" {
			noticeBanner(c, theme, theme.Success, s.manMsg)
		}

		ui.Row(c).Grow(1).FillWidth().Gap(12).Children(func() {
			// Left list
			card(c, theme, func() {
				ui.Text(c, fmt.Sprintf("%s (%d)", s.tr("群組清單", "Groups"), len(s.manGroups))).Bold()
				ui.Scroll(c).Grow(1).FillWidth().Children(func() {
					ui.Column(c).FillWidth().Gap(4).Children(func() {
						if len(s.manGroups) == 0 {
							ui.Text(c, s.tr("尚無群組", "No groups")).TextColor(theme.TextMuted)
							return
						}
						for _, g := range s.manGroups {
							grp := g
							btn := ui.Button(c.Key("grp-"+grp.ID), fmt.Sprintf("%s (%d)", grp.Name, len(grp.Codes))).FillWidth()
							if grp.ID == s.manSelectedID {
								btn.Background(theme.Accent.Alpha(0.15)).Border(1, theme.Accent)
							}
							if btn.Clicked() {
								s.selectManGroup(grp)
							}
						}
					})
				})
			}).Width(260).FillHeight()

			// Right editor
			card(c, theme, func() {
				title := s.tr("新增群組", "Create group")
				if s.manSelectedID != "" {
					title = s.tr("編輯群組", "Edit group")
				}
				ui.Text(c, title).FontSize(15).Bold()
				ui.Text(c, s.tr("群組名稱", "Group name")).FontSize(12).TextColor(theme.TextMuted)
				ui.TextInput(c.Key("man-name"), &s.manEditName).Placeholder(s.tr("例如：主力商品", "e.g. Core items"))

				ui.Text(c, s.tr("貨號清單（每行一筆，或以逗號分隔）", "Item codes (one per line or comma-separated)")).FontSize(12).TextColor(theme.TextMuted)
				ui.TextArea(c.Key("man-raw"), &s.manEditRaw).Grow(1).FillWidth()

				ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
					if s.manSelectedID != "" {
						if ui.Button(c, s.tr("刪除群組", "Delete group")).Disabled(s.manBusy).Clicked() {
							s.manDeleteConfirm = true
						}
					}
					ui.Spacer(c)
					if ui.PrimaryButton(c, s.tr("儲存群組", "Save group")).Disabled(s.manBusy).Clicked() {
						s.saveManGroup()
					}
				})
			}).Grow(1).FillHeight()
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
