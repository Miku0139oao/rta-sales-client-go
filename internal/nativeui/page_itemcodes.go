package nativeui

import (
	"fmt"
	"strings"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/egoist/mygo/ui"
)

// manUndoState keeps a group's item codes as they were before the last removal.
type manUndoState struct {
	groupID string
	label   string
	codes   []string
}

func (s *State) ensureManMaps() {
	if s.manPasteDrafts == nil {
		s.manPasteDrafts = make(map[string]string)
	}
	if s.manGroupDuplicate == nil {
		s.manGroupDuplicate = make(map[string]string)
	}
}

// manCodeMatches reports whether an item code or its product name contains q,
// which is lower case and trimmed.
func (s *State) manCodeMatches(code, q string) bool {
	// Every frame asks about every code again, so answers are kept per query;
	// the page has two search fields.
	known, ok := s.manMatches[q]
	if !ok {
		if s.manMatches == nil || len(s.manMatches) >= 2 {
			s.manMatches = make(map[string]map[string]bool, 2)
		}
		known = make(map[string]bool)
		s.manMatches[q] = known
	}
	match, ok := known[code]
	if !ok {
		match = strings.Contains(strings.ToLower(code), q) ||
			strings.Contains(strings.ToLower(s.latestArticleNames[code]), q)
		known[code] = match
	}
	return match
}

// manProductLabel names an item code the way people know it.
func (s *State) manProductLabel(code string) string {
	if name := s.latestArticleNames[code]; name != "" {
		return name
	}
	return code
}

func (s *State) renderItemCodesPage(c *ui.Context, p *palette) {
	s.ensureManMaps()
	if s.manCatalogEpoch != s.catalogEpoch {
		s.manCatalogEpoch = s.catalogEpoch
		s.refreshArticleNamesFromState()
	}
	busy := s.manBusy || s.manTransferKind != ""

	ui.Column(c).Fill().Padding(16, 24, 20, 24).Gap(12).Children(func() {
		if s.manErr != "" {
			noticeBannerTone(c, p, p.bad, iconAlert, s.manErr)
		}
		if s.manLoadErr != "" {
			s.actionNotice(c, p, "ic-retry", p.bad, iconAlert, s.tr("無法載入貨號群組：", "Could not load groups: ")+s.manLoadErr,
				s.tr("重試", "Retry"), busy || s.manLoading, s.refreshManGroups)
		}
		if s.manTransferNotice != "" {
			s.actionNotice(c, p, "ic-transfer", p.good, iconCheck, s.manTransferNotice,
				s.tr("關閉", "Dismiss"), false, func() { s.manTransferNotice = "" })
		}
		if len(s.manGroups) == 0 {
			s.renderManEmpty(c, p, busy)
			return
		}
		group, ok := findManCodeGroup(s.manGroups, s.manSelectedID)
		if !ok {
			group = s.manGroups[0]
		}
		ui.Row(c).FillWidth().Grow(1).Basis(0).MinHeight(0).Gap(16).AlignItems(ui.Stretch).Children(func() {
			s.renderManGroupList(c, p, group.ID, busy)
			s.renderManGroupDetail(c, p, group, busy)
		})
	})
}

func (s *State) renderManEmpty(c *ui.Context, p *palette, busy bool) {
	surfaceCard(c, p).FillWidth().Padding(56, 28, 56, 28).Center().Gap(10).Children(func() {
		if s.manLoading {
			ui.Spinner(c)
			ui.Text(c, s.tr("載入中…", "Loading…")).FontSize(14).TextColor(p.muted)
			return
		}
		ui.Icon(c, iconItemCode).Size(30, 30).TextColor(p.muted).Margin(0, 0, 4, 0)
		ui.Text(c, s.tr("把常看的商品放成一組", "Keep the products you follow together")).FontSize(18).Bold().TextColor(p.ink).Role(ui.RoleHeading)
		ui.Text(c, s.tr("例如一個品牌或這個月的主推商品。查詢銷售時選這一組，就只看這些商品。",
			"A brand, say, or this month's promotions. Pick the group in a report to see only those products.")).
			FontSize(14).TextColor(p.body).TextAlign(ui.Center).MaxWidth(440)
		ui.Row(c).Gap(8).Margin(8, 0, 0, 0).AlignItems(ui.Center).Children(func() {
			if softButton(c.Key("ic-empty-import"), p, s.tr("從備份還原", "Restore a backup"), nil, busy).Height(40).Clicked() {
				s.openManImportConfirm()
			}
			if primaryButton(c.Key("ic-empty-add"), p, s.tr("新增群組", "New group"), iconPlus, busy).Height(40).Clicked() {
				s.openManCreateDialog()
			}
		})
	})
}

// renderManGroupList is the left pane: find a group, pick it, or add one.
func (s *State) renderManGroupList(c *ui.Context, p *palette, selectedID string, busy bool) {
	query := strings.ToLower(strings.TrimSpace(s.manSearch))
	surfaceCard(c, p).Width(256).Shrink(0).Padding(12).Gap(10).Children(func() {
		ui.Row(c).FillWidth().Padding(0, 0, 0, 6).Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Text(c, s.tr("群組", "Groups")).FontSize(15).Bold().TextColor(p.ink).Grow(1).MinWidth(0).Role(ui.RoleHeading)
			if s.manTransferKind != "" {
				ui.Spinner(c)
			}
			if softButton(c.Key("ic-new"), p, s.tr("新增", "New"), iconPlus, busy).Height(30).PaddingX(10).
				Tooltip(s.tr("新增群組", "New group")).Clicked() {
				s.openManCreateDialog()
			}
			moreButton(c.Key("ic-more"), p, s.tr("備份與還原", "Back up and restore"), busy, func(m *ui.Menu) {
				if m.Item(s.tr("備份所有群組…", "Back up all groups…")).Chosen() {
					s.exportManCodes()
				}
				if m.Item(s.tr("從備份還原…", "Restore a backup…")).Chosen() {
					s.openManImportConfirm()
				}
			})
		})
		if len(s.manGroups) > 1 {
			searchBox(c, p, "ic-search", &s.manSearch, s.tr("找群組或商品", "Find a group or product"), 0)
		}
		ui.Scroll(c.Key("ic-groups")).FillWidth().Grow(1).Basis(0).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Gap(2).Children(func() {
				shown := 0
				for _, g := range s.manGroups {
					found := ""
					if query != "" && !strings.Contains(strings.ToLower(g.Name), query) {
						for _, code := range g.Codes {
							if s.manCodeMatches(code, query) {
								found = s.manProductLabel(code)
								break
							}
						}
						if found == "" {
							continue
						}
					}
					shown++
					if s.manGroupRow(c.Key("grp-"+g.ID), p, g, found, g.ID == selectedID).Clicked() && g.ID != selectedID {
						s.showManGroup(g)
					}
				}
				if shown == 0 {
					ui.Text(c, s.tr("找不到符合的群組或商品。", "No group or product matches.")).FontSize(13).TextColor(p.muted).Padding(8, 6, 8, 6)
				}
			})
		})
	})
}

func (s *State) manGroupRow(c *ui.Context, p *palette, g desktop.ManCodeGroup, found string, selected bool) ui.Element {
	height := float32(40)
	if found != "" {
		height = 54
	}
	btn := pressable(ui.ButtonBase(c), 0.99).Label(g.Name).FillWidth().Height(height).PaddingX(10).Gap(8).
		Radius(8).Justify(ui.Start).AlignItems(ui.Center)
	hover := progress(btn, "hover", btn.Hovered() && !selected, fadeMotion)
	lit := progress(btn, "selected", selected, fadeMotion)
	btn.Background(p.hover.Alpha(hover).Mix(p.navActive, lit)).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).AlignItems(ui.Start).Children(func() {
			ui.Text(c, g.Name).FontSize(14).FontWeight(labelWeight(selected)).TextColor(p.ink.Mix(p.accentInk, lit)).SingleLine()
			if found != "" {
				ui.Text(c, found).FontSize(12.5).TextColor(p.muted).SingleLine()
			}
		})
		ui.Text(c, fmt.Sprint(len(g.Codes))).FontSize(13).TextColor(p.muted.Mix(p.accentInk, lit)).NoWrap().FontFeatures("tnum")
	})
	return btn
}

// showManGroup opens a group in the right pane, its list from the top.
func (s *State) showManGroup(g desktop.ManCodeGroup) {
	s.selectManGroup(g)
	s.manCodeSearch = ""
	s.manCodeList = ui.ListState{}
	s.manUndo = manUndoState{}
}

// renderManGroupDetail is the right pane: the products of one group.
func (s *State) renderManGroupDetail(c *ui.Context, p *palette, g desktop.ManCodeGroup, busy bool) {
	surfaceCard(c.Key("grp-detail-"+g.ID), p).Grow(1).Basis(0).MinWidth(0).Padding(18, 20, 8, 20).Gap(14).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, g.Name).FontSize(20).Bold().TextColor(p.ink).SingleLine().Role(ui.RoleHeading)
				ui.Text(c, fmt.Sprintf(s.tr("%d 個商品", "%d products"), len(g.Codes))).FontSize(13).TextColor(p.muted).FontFeatures("tnum")
			})
			if softButton(c.Key("grp-sales"), p, s.tr("看這組的銷售", "See this group's sales"), iconAnalysis, busy || len(g.Codes) == 0).Height(36).Clicked() {
				s.requestManAction(func() { s.showGroupSales(g.ID) })
			}
			moreButton(c.Key("grp-more"), p, s.tr("群組選項", "Group options"), busy, func(m *ui.Menu) {
				if m.Item(s.tr("重新命名…", "Rename…")).Chosen() {
					s.openManRenameDialog(g)
				}
				if m.Item(s.tr("編輯整份貨號清單…", "Edit the whole code list…")).Chosen() {
					s.openManBulkDialog(g)
				}
				m.Separator()
				if m.Item(s.tr("刪除群組…", "Delete group…")).Danger().Chosen() {
					s.selectManGroup(g)
					s.openManDeleteDialog()
				}
			})
		})
		s.renderManAddRow(c, p, g, busy)
		if s.manUndo.groupID == g.ID {
			s.actionNotice(c, p, "ic-undo", p.info, iconInfo,
				fmt.Sprintf(s.tr("已移除「%s」。", "Removed “%s”."), s.manUndo.label),
				s.tr("復原", "Undo"), busy, s.undoManRemoval)
		}
		s.renderManProducts(c, p, g, busy)
	})
}

func (s *State) renderManAddRow(c *ui.Context, p *palette, g desktop.ManCodeGroup, busy bool) {
	draft := s.manPasteDrafts[g.ID]
	_, added, skipped := mergeNewManCodes(g.Codes, splitManCodes(draft))
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			input := ui.TextInput(c.Key("ic-paste"), &draft).Label(s.tr("要加入的貨號", "Item codes to add")).
				Placeholder(s.tr("輸入或貼上貨號", "Type or paste item codes")).
				Grow(1).MinWidth(0).Height(38).Disabled(busy)
			if input.Changed() {
				s.manPasteDrafts[g.ID] = draft
				s.manGroupDuplicate[g.ID] = ""
			}
			label := s.tr("加入", "Add")
			if len(added) > 1 {
				label = fmt.Sprintf(s.tr("加入 %d 個", "Add %d"), len(added))
			}
			add := primaryButton(c.Key("ic-add"), p, label, iconPlus, busy || len(added)+skipped == 0).Height(38).Clicked()
			if (add || input.Submitted()) && !busy && len(added)+skipped > 0 {
				s.addCodesToGroup(g.ID, draft)
				input.Focus()
			}
		})
		hint := s.tr("可以從 Excel 複製一整欄，一次貼上。", "You can copy a whole column from Excel and paste it here.")
		if msg := s.manGroupDuplicate[g.ID]; msg != "" {
			hint = msg
		} else if skipped > 0 {
			hint = fmt.Sprintf(s.tr("其中 %d 個已經在這一組，會自動略過。", "%d already in this group will be skipped."), skipped)
		}
		ui.Text(c, hint).FontSize(13).TextColor(p.muted)
	})
}

func (s *State) renderManProducts(c *ui.Context, p *palette, g desktop.ManCodeGroup, busy bool) {
	if len(g.Codes) == 0 {
		ui.Column(c).FillWidth().Grow(1).Center().Gap(6).Padding(24).Children(func() {
			ui.Text(c, s.tr("這一組還沒有商品", "No products in this group yet")).FontSize(15).FontWeight(600).TextColor(p.ink)
			ui.Text(c, s.tr("在上面輸入貨號就能加入。", "Add item codes above.")).FontSize(13).TextColor(p.muted)
		})
		return
	}
	codes := g.Codes
	if len(g.Codes) > 8 {
		searchBox(c, p, "ic-code-search", &s.manCodeSearch, s.tr("在這一組裡找商品", "Find a product in this group"), 0)
		if q := strings.ToLower(strings.TrimSpace(s.manCodeSearch)); q != "" {
			codes = nil
			for _, code := range g.Codes {
				if s.manCodeMatches(code, q) {
					codes = append(codes, code)
				}
			}
		}
	}
	unnamed := 0
	for _, code := range g.Codes {
		if s.latestArticleNames[code] == "" {
			unnamed++
		}
	}
	if len(codes) == 0 {
		ui.Column(c).FillWidth().Grow(1).Center().Children(func() {
			ui.Text(c, s.tr("這一組裡沒有符合的商品。", "No product in this group matches.")).FontSize(13).TextColor(p.muted)
		})
		return
	}
	s.manCodeList.Key = func(row int) any { return codes[row] }
	ui.List(c.Key("ic-products"), &s.manCodeList, len(codes), func(row int) {
		code := codes[row]
		name := s.latestArticleNames[code]
		ui.Row(c).FillWidth().Height(50).Padding(0, 4, 0, 4).Gap(12).AlignItems(ui.Center).
			BorderWidth(1, 0, 0, 0).BorderColor(p.subtleLine).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				if name == "" {
					ui.Text(c, code).FontSize(14).FontWeight(500).TextColor(p.ink).SingleLine().FontFeatures("tnum")
					return
				}
				ui.Text(c, name).FontSize(14).FontWeight(500).TextColor(p.ink).SingleLine()
				ui.Text(c, code).FontSize(12.5).TextColor(p.muted).SingleLine().FontFeatures("tnum")
			})
			if iconActionButton(c.Key("rm"), p, fmt.Sprintf(s.tr("移除 %s", "Remove %s"), s.manProductLabel(code)), iconX, busy).Clicked() {
				s.removeCodeFromGroup(g.ID, code)
			}
		})
	}).FillWidth().Grow(1).Basis(0).MinHeight(0)
	if unnamed > 0 {
		ui.Text(c, fmt.Sprintf(s.tr("%d 個貨號還沒有商品名稱；報表裡出現過就會自動補上。", "%d codes have no product name yet; it appears once they show up in a report."), unnamed)).
			FontSize(12.5).TextColor(p.muted).Margin(0, 0, 8, 0)
	}
}

// showGroupSales opens the analysis page filtered to one group.
func (s *State) showGroupSales(groupID string) {
	s.analysisGroupID = groupID
	s.navigateTo(pageAnalysis)
	s.refreshFilteredViews()
}

func (s *State) isManEditorDirty() bool {
	if s.manBulkDialogOpen {
		return s.isManBulkDirty()
	}
	for _, draft := range s.manPasteDrafts {
		if strings.TrimSpace(draft) != "" {
			return true
		}
	}
	return false
}

// replaceGroupCodes saves codes as the whole list of a group, then runs done.
func (s *State) replaceGroupCodes(groupID string, codes []string, done func()) {
	s.manBusy = true
	s.manErr = ""
	s.manDialogErr = ""
	s.runAsync(func() {
		updated, err := s.app.ReplaceManCodeGroupCodes(desktop.ReplaceManCodeGroupCodesRequest{ID: groupID, Codes: codes})
		s.update(func() {
			s.manBusy = false
			if err != nil {
				s.manErr = formatBackendError(s.settings.Locale, err)
				return
			}
			for i := range s.manGroups {
				if s.manGroups[i].ID == updated.ID {
					s.manGroups[i] = updated
					break
				}
			}
			if s.manSelectedID == updated.ID {
				s.manEditRaw = strings.Join(updated.Codes, "\n")
			}
			s.manUndo = manUndoState{}
			s.bumpCatalogEpoch()
			done()
		})
	})
}

func (s *State) addCodesToGroup(groupID, raw string) {
	if s.manBusy || s.manTransferKind != "" {
		return
	}
	saved, ok := findManCodeGroup(s.manGroups, groupID)
	if !ok {
		return
	}
	s.ensureManMaps()
	merged, added, skipped := mergeNewManCodes(saved.Codes, splitManCodes(raw))
	if len(added) == 0 {
		if skipped > 0 {
			s.manPasteDrafts[groupID] = ""
			s.manGroupDuplicate[groupID] = s.tr("這些貨號已經在這一組了。", "Those codes are already in this group.")
		}
		return
	}
	s.replaceGroupCodes(groupID, merged, func() {
		s.manPasteDrafts[groupID] = ""
		note := fmt.Sprintf(s.tr("已加入 %d 個商品。", "Added %d products."), len(added))
		if skipped > 0 {
			note += fmt.Sprintf(s.tr("略過 %d 個重複的。", " Skipped %d duplicates."), skipped)
		}
		s.manGroupDuplicate[groupID] = note
	})
}

func (s *State) removeCodeFromGroup(groupID, code string) {
	if s.manBusy || s.manTransferKind != "" {
		return
	}
	saved, ok := findManCodeGroup(s.manGroups, groupID)
	if !ok {
		return
	}
	before := append([]string(nil), saved.Codes...)
	s.replaceGroupCodes(groupID, removeManCode(saved.Codes, code), func() {
		s.manUndo = manUndoState{groupID: groupID, label: s.manProductLabel(code), codes: before}
	})
}

// undoManRemoval puts the last removed item code back where it was.
func (s *State) undoManRemoval() {
	if s.manBusy || s.manTransferKind != "" || s.manUndo.groupID == "" {
		return
	}
	s.replaceGroupCodes(s.manUndo.groupID, s.manUndo.codes, func() {})
}

func (s *State) openManCreateDialog() {
	if s.manBusy || s.manTransferKind != "" {
		return
	}
	s.manErr = ""
	s.manDialogErr = ""
	s.manNameErr = ""
	s.manNameDialogID = ""
	s.manNameDialogValue = ""
	s.manNameDialogOpen = true
}

func (s *State) openManRenameDialog(grp desktop.ManCodeGroup) {
	if s.manBusy || s.manTransferKind != "" {
		return
	}
	s.manErr = ""
	s.manDialogErr = ""
	s.manNameErr = ""
	s.manNameDialogID = grp.ID
	s.manNameDialogValue = grp.Name
	s.manNameDialogOpen = true
}

func (s *State) openManBulkDialog(grp desktop.ManCodeGroup) {
	if s.manBusy || s.manTransferKind != "" {
		return
	}
	s.manErr = ""
	s.manDialogErr = ""
	s.manBulkDialogID = grp.ID
	s.selectManGroup(grp)
	s.manBulkDialogOpen = true
}

func (s *State) renderManNameDialog(c *ui.Context, p *palette) {
	if !s.manNameDialogOpen {
		return
	}
	isRename := s.manNameDialogID != ""
	modal := ui.Modal(c, &s.manNameDialogOpen, func() {
		ui.Column(c).Width(420).Gap(14).Padding(6).Children(func() {
			title := s.tr("新增群組", "New group")
			if isRename {
				title = s.tr("重新命名群組", "Rename group")
			}
			ui.Text(c, title).FontSize(17).Bold().TextColor(p.ink)
			if s.manDialogErr != "" {
				noticeBannerTone(c, p, p.bad, iconAlert, s.manDialogErr)
			}
			ui.Column(c).FillWidth().Gap(5).Children(func() {
				ui.Text(c, s.tr("群組名稱", "Group name")).FontSize(13).FontWeight(500).TextColor(p.body)
				in := ui.TextInput(c.Key("ic-name-dlg-in"), &s.manNameDialogValue).
					Placeholder(s.tr("例如：這個月的主推", "e.g. Core items")).
					FillWidth().AutoFocus().Disabled(s.manBusy)
				if in.Changed() {
					s.manNameErr = ""
					s.manDialogErr = ""
				}
				if in.Submitted() && !s.manBusy {
					s.saveManGroupNameDialog()
				}
				if s.manNameErr != "" {
					ui.Text(c, s.manNameErr).FontSize(12.5).TextColor(p.bad.ink)
				}
			})
			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
				if softButton(c.Key("ic-name-dlg-cancel"), p, s.tr("取消", "Cancel"), nil, s.manBusy).Clicked() {
					s.manNameDialogOpen = false
					s.manNameErr = ""
					s.manDialogErr = ""
				}
				lbl := s.tr("儲存", "Save")
				if s.manBusy {
					lbl = s.tr("儲存中…", "Saving…")
				}
				if primaryButton(c.Key("ic-name-dlg-save"), p, lbl, iconCheck, s.manBusy).Clicked() {
					s.saveManGroupNameDialog()
				}
			})
		})
	})
	if modal.Dismissed() && s.manBusy {
		s.manNameDialogOpen = true
	}
}

func (s *State) saveManGroupNameDialog() {
	if s.manBusy || s.manTransferKind != "" {
		return
	}
	errMsg := validateManCodeGroupName(s.settings.Locale, s.manGroups, s.manNameDialogID, s.manNameDialogValue)
	s.manNameErr = errMsg
	s.manDialogErr = ""
	if errMsg != "" {
		return
	}
	name := strings.TrimSpace(s.manNameDialogValue)
	isRename := s.manNameDialogID != ""
	var codes []string
	if isRename {
		if saved, ok := findManCodeGroup(s.manGroups, s.manNameDialogID); ok {
			codes = append([]string(nil), saved.Codes...)
		}
	}
	req := desktop.SaveManCodeGroupRequest{
		ID:    s.manNameDialogID,
		Name:  name,
		Codes: codes,
	}
	s.manBusy = true
	s.manErr = ""
	s.manTransferNotice = ""
	s.runAsync(func() {
		saved, err := s.app.SaveManCodeGroup(req)
		var groups []desktop.ManCodeGroup
		if err == nil {
			groups, _ = s.app.ListManCodeGroups()
		}
		s.update(func() {
			s.manBusy = false
			if err != nil {
				s.manDialogErr = formatBackendError(s.settings.Locale, err)
				return
			}
			if groups != nil {
				s.manGroups = groups
			}
			s.ensureManMaps()
			s.selectManGroup(saved)
			s.manNameDialogOpen = false
			s.manNameErr = ""
			s.manDialogErr = ""
			s.bumpCatalogEpoch()
			if isRename {
				s.toast(s.tr("已更新群組名稱", "Group renamed"))
			} else {
				s.toast(s.tr("已建立群組", "Group created"))
			}
		})
	})
}

func (s *State) renderManBulkDialog(c *ui.Context, p *palette) {
	if !s.manBulkDialogOpen {
		return
	}
	saved, ok := findManCodeGroup(s.manGroups, s.manBulkDialogID)
	groupName := s.manEditName
	if ok {
		groupName = saved.Name
	}
	dirty := s.isManBulkDirty()
	uniqueCount := parseUniqueCodeCount(s.manEditRaw)
	modal := ui.Modal(c, &s.manBulkDialogOpen, func() {
		ui.Column(c).Width(560).Gap(12).Padding(6).Children(func() {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, fmt.Sprintf("%s — %s", s.tr("編輯貨號清單", "Edit item codes"), groupName)).FontSize(16.5).Bold().TextColor(p.ink).SingleLine()
					ui.Text(c, s.tr("每行一個貨號。重複的會自動略過。", "One item code per line. Duplicates are skipped.")).
						FontSize(12.5).TextColor(p.muted)
				})
				ui.Text(c, fmt.Sprintf("%d %s", uniqueCount, s.tr("個貨號", "codes"))).FontSize(12.5).FontWeight(600).TextColor(p.muted).NoWrap().FontFeatures("tnum")
			})
			if s.manDialogErr != "" {
				noticeBannerTone(c, p, p.bad, iconAlert, s.manDialogErr)
			}
			rawArea := ui.TextArea(c.Key("man-bulk-raw"), &s.manEditRaw).FillWidth().Height(320).Padding(10, 12, 10, 12).FontFeatures("tnum").Disabled(s.manBusy)
			if rawArea.Changed() {
				s.manDialogErr = ""
			}
			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
				if softButton(c.Key("man-bulk-cancel"), p, s.tr("取消", "Cancel"), nil, s.manBusy).Clicked() {
					s.manBulkDialogOpen = false
					s.resetManEditorToSaved()
				}
				saveLbl := s.tr("儲存", "Save")
				if s.manBusy {
					saveLbl = s.tr("儲存中…", "Saving…")
				}
				if primaryButton(c.Key("man-bulk-save"), p, saveLbl, iconCheck, s.manBusy || !dirty).Clicked() {
					s.saveManBulkDialog()
				}
			})
		})
	})
	if modal.Dismissed() {
		if s.manBusy {
			s.manBulkDialogOpen = true
		} else {
			s.resetManEditorToSaved()
		}
	}
}

func (s *State) isManBulkDirty() bool {
	if !s.manBulkDialogOpen {
		return false
	}
	return manEditorDirty(s.manGroups, s.manBulkDialogID, s.manEditName, s.manEditRaw, "")
}

func (s *State) saveManBulkDialog() {
	if s.manBusy || s.manTransferKind != "" || s.manBulkDialogID == "" {
		return
	}
	uniqueCodes, _ := uniqueManCodes(splitManCodes(s.manEditRaw))
	s.manBusy = true
	s.manErr = ""
	s.manDialogErr = ""
	s.runAsync(func() {
		updated, err := s.app.ReplaceManCodeGroupCodes(desktop.ReplaceManCodeGroupCodesRequest{
			ID:    s.manBulkDialogID,
			Codes: uniqueCodes,
		})
		s.update(func() {
			s.manBusy = false
			if err != nil {
				s.manDialogErr = formatBackendError(s.settings.Locale, err)
				return
			}
			for i := range s.manGroups {
				if s.manGroups[i].ID == updated.ID {
					s.manGroups[i] = updated
					break
				}
			}
			s.selectManGroup(updated)
			s.manBulkDialogOpen = false
			s.bumpCatalogEpoch()
			s.toast(fmt.Sprintf(s.tr("已儲存，共 %d 個貨號。", "Saved %d code(s)."), len(updated.Codes)))
		})
	})
}

func (s *State) renderManImportDialog(c *ui.Context, p *palette) {
	if !s.manImportConfirm {
		return
	}
	pageBusy := s.manBusy || s.manTransferKind != ""
	modal := ui.Modal(c, &s.manImportConfirm, func() {
		ui.Column(c).Width(440).Gap(14).Padding(6).Children(func() {
			ui.Text(c, s.tr("用備份取代所有群組？", "Replace all groups?")).FontSize(17).Bold().TextColor(p.ink)
			ui.Text(c, s.tr("目前的群組會全部換成備份檔裡的內容，無法復原。", "Importing replaces every existing item-code group. This cannot be undone.")).
				FontSize(13.5).TextColor(p.body)
			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
				if softButton(c.Key("ic-imp-cancel"), p, s.tr("取消", "Cancel"), nil, pageBusy).Clicked() {
					s.manImportConfirm = false
				}
				if dangerButton(c.Key("ic-imp-confirm"), p, s.tr("選擇備份檔", "Choose a backup"), iconUpload, pageBusy).Clicked() {
					s.manImportConfirm = false
					s.importManCodes()
				}
			})
		})
	})
	if modal.Dismissed() && pageBusy {
		s.manImportConfirm = true
	}
}

func (s *State) renderManDeleteDialog(c *ui.Context, p *palette) {
	if !s.manDeleteConfirm {
		return
	}
	saved, ok := findManCodeGroup(s.manGroups, s.manSelectedID)
	name := s.manEditName
	if ok {
		name = saved.Name
	}
	modal := ui.Modal(c, &s.manDeleteConfirm, func() {
		ui.Column(c).Width(420).Gap(14).Padding(6).Children(func() {
			ui.Text(c, s.tr("刪除群組？", "Delete group?")).FontSize(17).Bold().TextColor(p.ink)
			ui.Text(c, fmt.Sprintf(
				s.tr("「%s」和裡面的貨號清單會一起刪除，無法復原。", "This deletes “%s” and all of its item codes. This action cannot be undone."),
				name,
			)).FontSize(13.5).TextColor(p.body)
			if s.manDialogErr != "" {
				noticeBannerTone(c, p, p.bad, iconAlert, s.manDialogErr)
			}
			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
				if softButton(c.Key("ic-del-cancel"), p, s.tr("取消", "Cancel"), nil, s.manBusy).Clicked() {
					s.manDeleteConfirm = false
					s.manDialogErr = ""
				}
				delLabel := s.tr("刪除", "Delete")
				if s.manBusy {
					delLabel = s.tr("刪除中…", "Deleting…")
				}
				if dangerButton(c.Key("ic-del-confirm"), p, delLabel, iconTrash, s.manBusy).Clicked() {
					s.deleteManGroup(s.manSelectedID)
				}
			})
		})
	})
	if modal.Dismissed() {
		if s.manBusy {
			s.manDeleteConfirm = true
		} else {
			s.manDialogErr = ""
		}
	}
}

func (s *State) renderManUnsavedDialog(c *ui.Context, p *palette) {
	if !s.manUnsavedOpen {
		return
	}
	modal := ui.Modal(c, &s.manUnsavedOpen, func() {
		ui.Column(c).Width(420).Gap(14).Padding(6).Children(func() {
			ui.Text(c, s.tr("還有沒加入的貨號", "Some item codes are not added yet")).FontSize(17).Bold().TextColor(p.ink)
			ui.Text(c, s.tr("輸入框裡的貨號還沒按「加入」，離開就會清掉。", "The codes in the box have not been added. Leaving now clears them.")).
				FontSize(13.5).TextColor(p.body)
			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
				if softButton(c.Key("ic-unsaved-keep"), p, s.tr("繼續編輯", "Keep editing"), nil, false).Clicked() {
					s.manUnsavedOpen = false
					s.manPendingAction = nil
				}
				if dangerButton(c.Key("ic-unsaved-discard"), p, s.tr("不要了，離開", "Discard"), nil, false).Clicked() {
					act := s.manPendingAction
					s.manUnsavedOpen = false
					s.manPendingAction = nil
					s.resetManEditorToSaved()
					if act != nil {
						act()
					}
				}
			})
		})
	})
	if modal.Dismissed() {
		s.manPendingAction = nil
	}
}

func (s *State) requestManAction(action func()) {
	if s.isManEditorDirty() {
		s.manPendingAction = action
		s.manUnsavedOpen = true
		return
	}
	action()
}

func (s *State) resetManEditorToSaved() {
	if s.manPasteDrafts != nil {
		clear(s.manPasteDrafts)
	}
	s.manNameErr = ""
	s.manDialogErr = ""
	if saved, ok := findManCodeGroup(s.manGroups, s.manSelectedID); ok {
		s.manEditName = saved.Name
		s.manEditRaw = strings.Join(saved.Codes, "\n")
	} else {
		s.manEditName = ""
		s.manEditRaw = ""
	}
}

func (s *State) selectManGroup(g desktop.ManCodeGroup) {
	s.manSelectedID = g.ID
	s.manEditName = g.Name
	s.manEditRaw = strings.Join(g.Codes, "\n")
	s.manNameErr = ""
	s.manDialogErr = ""
	s.manErr = ""
}

func (s *State) openManImportConfirm() {
	if s.manBusy || s.manTransferKind != "" {
		return
	}
	s.manErr = ""
	s.manTransferNotice = ""
	s.manImportConfirm = true
}

func (s *State) openManDeleteDialog() {
	if s.manBusy || s.manTransferKind != "" || s.manSelectedID == "" {
		return
	}
	s.manErr = ""
	s.manDialogErr = ""
	s.manDeleteConfirm = true
}

func (s *State) refreshManGroups() {
	s.manLoading = true
	s.manLoadErr = ""
	s.runAsync(func() {
		groups, err := s.app.ListManCodeGroups()
		s.update(func() {
			s.manLoading = false
			if err != nil {
				s.manLoadErr = formatBackendError(s.settings.Locale, err)
				return
			}
			s.manGroups = groups
			s.manLoadErr = ""
			s.refreshArticleNamesFromState()
			if s.manSelectedID != "" {
				if saved, ok := findManCodeGroup(groups, s.manSelectedID); ok && !s.isManEditorDirty() {
					s.selectManGroup(saved)
				} else if !ok {
					s.manSelectedID = ""
					s.manEditName = ""
					s.manEditRaw = ""
				}
			} else if len(groups) > 0 && !s.isManEditorDirty() {
				s.selectManGroup(groups[0])
			}
		})
	})
}

func (s *State) deleteManGroup(id string) {
	if id == "" || s.manBusy || s.manTransferKind != "" {
		return
	}
	s.manBusy = true
	s.manErr = ""
	s.manDialogErr = ""
	s.runAsync(func() {
		err := s.app.DeleteManCodeGroup(id)
		var groups []desktop.ManCodeGroup
		if err == nil {
			groups, _ = s.app.ListManCodeGroups()
		}
		s.update(func() {
			s.manBusy = false
			if err != nil {
				s.manDialogErr = formatBackendError(s.settings.Locale, err)
				return
			}
			s.manDeleteConfirm = false
			s.ensureManMaps()
			delete(s.manPasteDrafts, id)
			delete(s.manGroupDuplicate, id)
			s.manGroups = groups
			s.manSelectedID = ""
			s.manEditName = ""
			s.manEditRaw = ""
			s.manNameErr = ""
			s.manDialogErr = ""
			if len(groups) > 0 {
				s.selectManGroup(groups[0])
			}
			s.bumpCatalogEpoch()
			s.toast(s.tr("群組已刪除", "Group deleted"))
		})
	})
}

func (s *State) importManCodes() {
	if s.manBusy || s.manTransferKind != "" {
		return
	}
	s.manTransferKind = "import"
	s.manErr = ""
	s.manTransferNotice = ""
	s.runAsync(func() {
		res, err := s.app.ImportManCodeCatalog()
		var groups []desktop.ManCodeGroup
		var listErr error
		if err == nil && !res.Cancelled {
			groups, listErr = s.app.ListManCodeGroups()
		}
		s.update(func() {
			s.manTransferKind = ""
			if err != nil {
				s.manErr = formatBackendError(s.settings.Locale, err)
				return
			}
			if res.Cancelled {
				return
			}
			if listErr != nil {
				groups = res.Groups
				s.manLoadErr = formatBackendError(s.settings.Locale, listErr)
			} else {
				s.manLoadErr = ""
			}
			s.manGroups = groups
			s.manPasteDrafts = make(map[string]string)
			s.manGroupDuplicate = make(map[string]string)
			s.manSelectedID = ""
			s.manEditName = ""
			s.manEditRaw = ""
			s.manNameErr = ""
			s.manDialogErr = ""
			s.manSearch = ""
			if len(groups) > 0 {
				s.selectManGroup(groups[0])
			}
			s.bumpCatalogEpoch()
			s.manTransferNotice = fmt.Sprintf(s.tr("已還原 %d 個群組。", "Restored %d groups."), len(groups))
		})
	})
}

func (s *State) exportManCodes() {
	if s.manBusy || s.manTransferKind != "" {
		return
	}
	s.manTransferKind = "export"
	s.manErr = ""
	s.manTransferNotice = ""
	s.runAsync(func() {
		res, err := s.app.ExportManCodeCatalog()
		s.update(func() {
			s.manTransferKind = ""
			if err != nil {
				s.manErr = formatBackendError(s.settings.Locale, err)
				return
			}
			if res.Cancelled {
				return
			}
			s.manTransferNotice = s.tr("群組已備份到：", "Groups backed up to ") + res.Path
		})
	})
}
