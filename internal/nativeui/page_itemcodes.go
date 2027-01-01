package nativeui

import (
	"fmt"
	"strings"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/egoist/mygo/ui"
)

func (s *State) ensureManMaps() {
	if s.manExpanded == nil {
		s.manExpanded = make(map[string]bool)
	}
	if s.manPasteDrafts == nil {
		s.manPasteDrafts = make(map[string]string)
	}
	if s.manGroupDuplicate == nil {
		s.manGroupDuplicate = make(map[string]string)
	}
}

func (s *State) expandManGroupsMatchingQuery(query string) {
	q := strings.ToLower(strings.TrimSpace(query))
	var idKey strings.Builder
	idKey.WriteString(q)
	idKey.WriteByte(0)
	for i, g := range s.manGroups {
		if i > 0 {
			idKey.WriteByte(',')
		}
		idKey.WriteString(g.ID)
	}
	key := idKey.String()
	if key == s.manLastSearchExpand {
		return
	}
	s.manLastSearchExpand = key
	if q == "" {
		return
	}
	s.ensureManMaps()
	for _, g := range s.manGroups {
		for _, code := range g.Codes {
			if strings.Contains(strings.ToLower(code), q) {
				s.manExpanded[g.ID] = true
				break
			}
		}
	}
}

func (s *State) renderItemCodesPage(c *ui.Context, p *palette) {
	s.ensureManMaps()
	if s.manCatalogEpoch != s.catalogEpoch {
		s.manCatalogEpoch = s.catalogEpoch
		s.refreshArticleNamesFromState()
	}

	pageBusy := s.manBusy || s.manTransferKind != ""
	importLabel := s.tr("匯入", "Import")
	if s.manTransferKind == "import" {
		importLabel = s.tr("匯入中…", "Importing…")
	}
	exportLabel := s.tr("匯出", "Export")
	if s.manTransferKind == "export" {
		exportLabel = s.tr("匯出中…", "Exporting…")
	}

	s.expandManGroupsMatchingQuery(s.manSearch)
	visibleGroups := filterManCodeGroups(s.manGroups, s.manSearch)
	searchLower := strings.ToLower(strings.TrimSpace(s.manSearch))

	ui.Scroll(c).Fill().Padding(20, 28, 32, 28).Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).MaxWidth(960).FillWidth().Gap(14).Children(func() {
				// Compact header toolbar
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
					ui.Text(c, fmt.Sprintf("%d %s", len(s.manGroups), s.tr("個組別", "groups"))).
						FontSize(13).TextColor(p.muted).NoWrap()
					ui.Spacer(c)
					if softButton(c.Key("ic-export"), p, exportLabel, iconDownload, pageBusy).Clicked() {
						s.exportManCodes()
					}
					if softButton(c.Key("ic-import"), p, importLabel, iconUpload, pageBusy).Clicked() {
						s.openManImportConfirm()
					}
					if primaryButton(c.Key("ic-new"), p, s.tr("新增組別", "New group"), iconPlus, pageBusy).Clicked() {
						s.openManCreateDialog()
					}
				})

				if s.manErr != "" {
					noticeBannerTone(c, p, p.bad, iconAlert, s.manErr)
				}
				if s.manTransferNotice != "" {
					noticeBannerTone(c, p, p.good, iconCheck, s.manTransferNotice)
				} else if s.manMsg != "" {
					noticeBannerTone(c, p, p.good, iconCheck, s.manMsg)
				}

				// Search box above the accordion list (matches Wails ItemCodesPage)
				if len(s.manGroups) > 0 {
					searchBox(c, p, "ic-search", &s.manSearch, s.tr("搜尋組別名稱或貨號代碼…", "Search groups or item codes…"), 0)
				}

				// Loading state
				if s.manLoading && len(s.manGroups) == 0 {
					surfaceCard(c, p).FillWidth().Padding(44, 24, 44, 24).Center().Gap(10).Children(func() {
						ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
							ui.Spinner(c)
							ui.Text(c, s.tr("載入中…", "Loading…")).FontSize(13.5).TextColor(p.muted)
						})
					})
					return
				}

				// Load error state
				if s.manLoadErr != "" && len(s.manGroups) == 0 {
					surfaceCard(c, p).FillWidth().Padding(40, 24, 40, 24).Center().Gap(10).Children(func() {
						ui.Text(c, s.tr("無法載入貨號群組", "Failed to load item code groups")).FontSize(15.5).Bold().TextColor(p.ink)
						ui.Text(c, s.manLoadErr).FontSize(13).TextColor(p.muted).TextAlign(ui.Center)
						if softButton(c.Key("ic-retry"), p, s.tr("重試", "Retry"), iconRefresh, false).Clicked() {
							s.refreshManGroups()
						}
					})
					return
				}

				// Empty state
				if len(s.manGroups) == 0 {
					surfaceCard(c, p).FillWidth().Padding(48, 24, 48, 24).Center().Gap(10).Children(func() {
						ui.Icon(c, iconItemCode).Size(28, 28).TextColor(p.muted.Alpha(0.7))
						ui.Text(c, s.tr("尚未建立群組", "No code groups yet")).FontSize(16).Bold().TextColor(p.ink)
						ui.Text(c, s.tr("建立群組後，可在銷售分析只追蹤這些商品。", "Create a group to focus sales analysis on specific products.")).FontSize(13).TextColor(p.muted).TextAlign(ui.Center)
						if primaryButton(c.Key("ic-empty-add"), p, s.tr("新增組別", "New group"), iconPlus, pageBusy).Clicked() {
							s.openManCreateDialog()
						}
					})
					return
				}

				if s.manLoadErr != "" {
					ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
						noticeBannerTone(c, p, p.bad, iconAlert, s.manLoadErr)
						if softButton(c.Key("ic-retry-inline"), p, s.tr("重試", "Retry"), iconRefresh, pageBusy).Clicked() {
							s.refreshManGroups()
						}
					})
				}

				// No search matches
				if len(visibleGroups) == 0 {
					surfaceCard(c, p).FillWidth().Padding(36, 24, 36, 24).Center().Gap(8).Children(func() {
						ui.Text(c, s.tr("沒有符合搜尋條件的群組", "No groups match this search")).FontSize(14).TextColor(p.muted)
						if ghostButton(c.Key("ic-clear-search"), p, s.tr("清除搜尋", "Clear search"), nil, false).Height(28).Clicked() {
							s.manSearch = ""
						}
					})
					return
				}

				// Single-column accordion list of groups
				for _, g := range visibleGroups {
					grp := g
					expanded := s.manExpanded[grp.ID]
					s.renderManGroupAccordionItem(c, p, grp, expanded, pageBusy, searchLower)
				}
			})
		})
	})
}

func (s *State) renderManGroupAccordionItem(c *ui.Context, p *palette, grp desktop.ManCodeGroup, expanded, pageBusy bool, searchLower string) {
	surfaceCard(c.Key("grp-card-"+grp.ID), p).FillWidth().Children(func() {
		// Header row: click title area to toggle expand/collapse
		ui.Row(c).FillWidth().Padding(12, 14, 12, 14).Gap(10).AlignItems(ui.Center).Children(func() {
			toggleBtn := pressable(ui.ButtonBase(c.Key("grp-toggle-"+grp.ID)), 0.99).
				Label(fmt.Sprintf("%s (%d)", grp.Name, len(grp.Codes))).
				Grow(1).
				MinWidth(0).
				Height(34).
				PaddingX(4).
				Gap(10).
				Radius(6).
				Justify(ui.Start).
				AlignItems(ui.Center)
			hov := progress(toggleBtn, "hover", toggleBtn.Hovered(), fadeMotion)
			toggleBtn.Background(p.hover.Alpha(hov * 0.65)).Children(func() {
				chev := iconChevronRight
				if expanded {
					chev = iconChevronDown
				}
				ui.Icon(c, chev).Size(16, 16).TextColor(p.muted).Shrink(0)
				ui.Text(c, grp.Name).FontSize(14.5).Bold().TextColor(p.ink).SingleLine().Shrink(1)
				ui.Text(c, fmt.Sprintf("%d %s", len(grp.Codes), s.tr("個代碼", "codes"))).
					FontSize(12.5).TextColor(p.muted).NoWrap().Shrink(0).FontFeatures("tnum")
			})
			if toggleBtn.Clicked() {
				s.manExpanded[grp.ID] = !expanded
			}

			ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
				if softButton(c.Key("grp-rename-"+grp.ID), p, s.tr("重新命名", "Rename"), iconEdit, pageBusy).Height(30).PaddingX(10).Clicked() {
					s.openManRenameDialog(grp)
				}
				delBtn := pressable(ui.ButtonBase(c.Key("grp-del-"+grp.ID)), 0.90).
					Label(fmt.Sprintf(s.tr("刪除 %s", "Delete %s"), grp.Name)).
					Tooltip(s.tr("刪除組別", "Delete group")).
					Disabled(pageBusy).
					Size(30, 30).
					Radius(6).
					Center().
					Shrink(0)
				dhov := progress(delBtn, "hover", delBtn.Hovered() && !pageBusy, fadeMotion)
				delColor := p.muted.Mix(p.bad.ink, dhov)
				delBtn.Background(p.bad.background.Alpha(dhov * 0.85)).Children(func() {
					ui.Icon(c, iconTrash).Size(15, 15).TextColor(delColor)
				})
				if delBtn.Clicked() {
					s.selectManGroup(grp)
					s.openManDeleteDialog()
				}
			})
		})

		if !expanded {
			return
		}

		// Expanded body: compact wrapped chips + inline add/paste + bulk edit action
		ui.Box(c).FillWidth().Height(1).Background(p.subtleLine)
		ui.Column(c).FillWidth().Padding(14, 18, 16, 18).Gap(12).Children(func() {
			if len(grp.Codes) == 0 {
				ui.Text(c, s.tr("這個組別還沒有代碼，可在下方直接輸入或貼上。", "No codes in this group yet. Type or paste codes below.")).
					FontSize(12.5).TextColor(p.muted)
			} else {
				// Scannable wrapped code chips instead of 100 tall bordered rows.
				// Large groups (>40 codes) scroll within a comfortable viewport so the
				// inline add input stays immediately reachable below.
				renderChips := func() {
					ui.Row(c).FillWidth().Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
						for _, code := range grp.Codes {
							itemCode := code
							artName := s.latestArticleNames[itemCode]
							matched := searchLower != "" && strings.Contains(strings.ToLower(itemCode), searchLower)
							chipBg := p.panelInset
							chipBorder := p.subtleLine
							if matched {
								chipBg = p.navActive
								chipBorder = p.activeLine
							}
							ui.Row(c.Key("chip-"+grp.ID+"-"+itemCode)).
								Height(28).
								Padding(0, 4, 0, 10).
								Gap(5).
								Radius(7).
								Background(chipBg).
								Border(1, chipBorder).
								AlignItems(ui.Center).
								MaxWidth(320).
								Children(func() {
									ui.Text(c, itemCode).FontSize(12.5).FontWeight(600).TextColor(p.ink).NoWrap().Shrink(0).FontFeatures("tnum")
									if artName != "" {
										ui.Text(c, artName).FontSize(12.5).TextColor(p.muted).SingleLine().Shrink(1).MinWidth(0)
									}
									rmBtn := pressable(ui.ButtonBase(c.Key("rmcode-"+grp.ID+"-"+itemCode)), 0.88).
										Label(fmt.Sprintf(s.tr("刪除 %s", "Delete %s"), itemCode)).
										Tooltip(fmt.Sprintf(s.tr("移除 %s", "Remove %s"), itemCode)).
										Disabled(pageBusy).
										Size(20, 20).
										Radius(4).
										Center().
										Shrink(0)
									rhov := progress(rmBtn, "hover", rmBtn.Hovered() && !pageBusy, fadeMotion)
									rmColor := p.muted.Mix(p.bad.ink, rhov)
									rmBtn.Background(p.bad.background.Alpha(rhov)).Children(func() {
										ui.Icon(c, iconX).Size(12, 12).TextColor(rmColor)
									})
									if rmBtn.Clicked() {
										s.removeCodeFromGroup(grp.ID, itemCode)
									}
								})
						}
					})
				}
				if len(grp.Codes) > 40 {
					ui.Scroll(c.Key("chips-scroll-" + grp.ID)).FillWidth().MaxHeight(340).Children(renderChips)
				} else {
					renderChips()
				}
			}

			ui.Box(c).FillWidth().Height(1).Background(p.subtleLine)

			// Inline quick add/paste bar
			draft := s.manPasteDrafts[grp.ID]
			parsedPaste := splitManCodes(draft)
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					pasteIn := ui.TextInput(c.Key("ic-paste-"+grp.ID), &draft).
						Placeholder(s.tr("輸入或貼上代碼（空白或逗號分隔）", "Enter or paste codes (spaces or commas)")).
						Grow(1).MinWidth(220).Height(34).Disabled(pageBusy)
					if pasteIn.Changed() {
						s.manPasteDrafts[grp.ID] = draft
						s.manGroupDuplicate[grp.ID] = ""
						s.manMsg = ""
						s.manTransferNotice = ""
					}
					if pasteIn.Submitted() && !pageBusy && len(parsedPaste) > 0 {
						s.addCodesToGroup(grp.ID, draft)
					}
					addLabel := s.tr("加入代碼", "Add codes")
					if len(parsedPaste) > 0 {
						addLabel = fmt.Sprintf("%s (%d)", addLabel, len(parsedPaste))
					}
					if primaryButton(c.Key("ic-add-"+grp.ID), p, addLabel, iconPlus, pageBusy || len(parsedPaste) == 0).Height(34).Clicked() {
						s.addCodesToGroup(grp.ID, draft)
					}
					if softButton(c.Key("ic-bulk-"+grp.ID), p, s.tr("批次編輯代碼", "Bulk edit"), iconFileText, pageBusy).Height(34).Clicked() {
						s.openManBulkDialog(grp)
					}
				})
				if dupMsg := s.manGroupDuplicate[grp.ID]; dupMsg != "" {
					ui.Text(c, dupMsg).FontSize(12.5).TextColor(p.warn.ink)
				}
			})
		})
	})
}

func (s *State) openManCreateDialog() {
	if s.manBusy || s.manTransferKind != "" {
		return
	}
	s.manErr = ""
	s.manMsg = ""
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
	s.manMsg = ""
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
	s.manMsg = ""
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
			title := s.tr("新增組別", "New group")
			if isRename {
				title = s.tr("重新命名組別", "Rename group")
			}
			ui.Text(c, title).FontSize(17).Bold().TextColor(p.ink)
			if s.manDialogErr != "" {
				noticeBannerTone(c, p, p.bad, iconAlert, s.manDialogErr)
			}
			ui.Column(c).FillWidth().Gap(5).Children(func() {
				ui.Text(c, s.tr("組別名稱", "Group name")).FontSize(13).FontWeight(500).TextColor(p.body)
				in := ui.TextInput(c.Key("ic-name-dlg-in"), &s.manNameDialogValue).
					Placeholder(s.tr("例如：主力商品", "e.g. Core items")).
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
	s.manMsg = ""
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
			if !isRename {
				s.manExpanded[saved.ID] = true
			}
			s.selectManGroup(saved)
			s.manNameDialogOpen = false
			s.manNameErr = ""
			s.manDialogErr = ""
			s.bumpCatalogEpoch()
			if isRename {
				s.manMsg = s.tr("已更新組別名稱", "Group renamed")
			} else {
				s.manMsg = s.tr("已建立組別", "Group created")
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
					ui.Text(c, fmt.Sprintf("%s — %s", s.tr("批次編輯代碼", "Bulk edit codes"), groupName)).FontSize(16.5).Bold().TextColor(p.ink).SingleLine()
					ui.Text(c, s.tr("每行一筆，也支援空白、逗號或全形逗號分隔；重複代碼會自動略過。", "One per line, or separated by spaces/commas. Duplicates are removed automatically.")).
						FontSize(12.5).TextColor(p.muted)
				})
				ui.Text(c, fmt.Sprintf("%d %s", uniqueCount, s.tr("筆不重複", "unique"))).FontSize(12.5).FontWeight(600).TextColor(p.muted).NoWrap().FontFeatures("tnum")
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
				saveLbl := s.tr("儲存代碼", "Save codes")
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
			s.manMsg = fmt.Sprintf(s.tr("已更新 %d 個代碼。", "Saved %d code(s)."), len(updated.Codes))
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
			ui.Text(c, s.tr("取代全部組別？", "Replace all groups?")).FontSize(17).Bold().TextColor(p.ink)
			ui.Text(c, s.tr("匯入會取代現有全部商品代碼組別。這個動作無法復原。", "Importing replaces every existing item-code group. This cannot be undone.")).
				FontSize(13.5).TextColor(p.body)
			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
				if softButton(c.Key("ic-imp-cancel"), p, s.tr("取消", "Cancel"), nil, pageBusy).Clicked() {
					s.manImportConfirm = false
				}
				if dangerButton(c.Key("ic-imp-confirm"), p, s.tr("選擇檔案並匯入", "Choose a file and import"), iconUpload, pageBusy).Clicked() {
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
			ui.Text(c, s.tr("刪除組別？", "Delete group?")).FontSize(17).Bold().TextColor(p.ink)
			ui.Text(c, fmt.Sprintf(
				s.tr("將刪除「%s」及其全部商品代碼。這個動作無法復原。", "This deletes “%s” and all of its item codes. This action cannot be undone."),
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
			ui.Text(c, s.tr("放棄未儲存的變更？", "Discard unsaved changes?")).FontSize(17).Bold().TextColor(p.ink)
			ui.Text(c, s.tr("商品代碼組別有尚未儲存的變更。如果現在離開，這些修改將會遺失。", "This item code group has unsaved changes. Leaving now will discard them.")).
				FontSize(13.5).TextColor(p.body)
			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
				if softButton(c.Key("ic-unsaved-keep"), p, s.tr("繼續編輯", "Keep editing"), nil, false).Clicked() {
					s.manUnsavedOpen = false
					s.manPendingAction = nil
				}
				if dangerButton(c.Key("ic-unsaved-discard"), p, s.tr("放棄變更", "Discard"), nil, false).Clicked() {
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

func (s *State) isManEditorDirty() bool {
	if s.manBulkDialogOpen {
		return manEditorDirty(s.manGroups, s.manBulkDialogID, s.manEditName, s.manEditRaw, "")
	}
	for _, draft := range s.manPasteDrafts {
		if strings.TrimSpace(draft) != "" {
			return true
		}
	}
	return manEditorDirty(s.manGroups, s.manSelectedID, s.manEditName, s.manEditRaw, s.manPasteDraft)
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
	s.manPasteDraft = ""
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

func (s *State) startNewManGroup() {
	s.manSelectedID = ""
	s.manEditName = ""
	s.manEditRaw = ""
	s.manPasteDraft = ""
	s.manNameErr = ""
	s.manDialogErr = ""
	s.manErr = ""
	s.manMsg = ""
	s.manDuplicateNotice = ""
	s.manTransferNotice = ""
	s.manFocusName = true
}

func (s *State) selectManGroup(g desktop.ManCodeGroup) {
	s.manSelectedID = g.ID
	s.manEditName = g.Name
	s.manEditRaw = strings.Join(g.Codes, "\n")
	s.manPasteDraft = ""
	s.manNameErr = ""
	s.manDialogErr = ""
	s.manErr = ""
	s.manMsg = ""
	s.manDuplicateNotice = ""
}

func (s *State) openManImportConfirm() {
	if s.manBusy || s.manTransferKind != "" {
		return
	}
	s.manErr = ""
	s.manMsg = ""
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
					s.manPasteDraft = ""
				}
			} else if len(groups) > 0 && !s.isManEditorDirty() {
				s.selectManGroup(groups[0])
			}
		})
	})
}

func (s *State) saveManGroup() {
	if s.manBusy || s.manTransferKind != "" {
		return
	}
	s.manNameErr = validateManCodeGroupName(s.settings.Locale, s.manGroups, s.manSelectedID, s.manEditName)
	s.manDialogErr = ""
	if s.manNameErr != "" {
		return
	}
	uniqueCodes, _ := uniqueManCodes(splitManCodes(s.manEditRaw))
	req := desktop.SaveManCodeGroupRequest{
		ID:    s.manSelectedID,
		Name:  strings.TrimSpace(s.manEditName),
		Codes: uniqueCodes,
	}
	s.manBusy = true
	s.manErr = ""
	s.manMsg = ""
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
			s.selectManGroup(saved)
			s.bumpCatalogEpoch()
			s.manMsg = s.tr("組別已儲存", "Group saved")
		})
	})
}

func (s *State) addCodesToGroup(groupID, raw string) {
	if s.manBusy || s.manTransferKind != "" || groupID == "" {
		return
	}
	saved, ok := findManCodeGroup(s.manGroups, groupID)
	if !ok {
		return
	}
	incoming := splitManCodes(raw)
	if len(incoming) == 0 {
		return
	}
	s.ensureManMaps()
	merged, added, skipped := mergeNewManCodes(saved.Codes, incoming)
	if skipped > 0 {
		s.manGroupDuplicate[groupID] = fmt.Sprintf(s.tr("已略過 %d 個重複代碼。", "Skipped %d duplicate code(s)."), skipped)
	} else {
		s.manGroupDuplicate[groupID] = ""
	}
	if len(added) == 0 {
		s.manPasteDrafts[groupID] = ""
		return
	}
	s.manBusy = true
	s.manErr = ""
	s.manDialogErr = ""
	s.runAsync(func() {
		updated, err := s.app.ReplaceManCodeGroupCodes(desktop.ReplaceManCodeGroupCodesRequest{
			ID:    saved.ID,
			Codes: merged,
		})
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
			s.manPasteDrafts[groupID] = ""
			if s.manSelectedID == updated.ID {
				s.manEditRaw = strings.Join(updated.Codes, "\n")
			}
			s.bumpCatalogEpoch()
			s.manMsg = fmt.Sprintf(s.tr("已加入 %d 個代碼。", "Added %d code(s)."), len(added))
		})
	})
}

func (s *State) addCodesToSelectedGroup() {
	s.addCodesToGroup(s.manSelectedID, s.manPasteDraft)
}

func (s *State) removeCodeFromGroup(groupID, code string) {
	if s.manBusy || s.manTransferKind != "" {
		return
	}
	saved, ok := findManCodeGroup(s.manGroups, groupID)
	if !ok {
		return
	}
	nextCodes := removeManCode(saved.Codes, code)
	s.manBusy = true
	s.manErr = ""
	s.manDialogErr = ""
	s.runAsync(func() {
		updated, err := s.app.ReplaceManCodeGroupCodes(desktop.ReplaceManCodeGroupCodesRequest{
			ID:    groupID,
			Codes: nextCodes,
		})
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
			s.bumpCatalogEpoch()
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
			delete(s.manExpanded, id)
			delete(s.manPasteDrafts, id)
			delete(s.manGroupDuplicate, id)
			s.manGroups = groups
			s.manSelectedID = ""
			s.manEditName = ""
			s.manEditRaw = ""
			s.manPasteDraft = ""
			s.manNameErr = ""
			s.manDialogErr = ""
			s.manDuplicateNotice = ""
			if len(groups) > 0 {
				s.selectManGroup(groups[0])
			}
			s.bumpCatalogEpoch()
			s.manMsg = s.tr("組別已刪除", "Group deleted")
		})
	})
}

func (s *State) importManCodes() {
	if s.manBusy || s.manTransferKind != "" {
		return
	}
	s.manTransferKind = "import"
	s.manErr = ""
	s.manMsg = ""
	s.manTransferNotice = ""
	s.manDuplicateNotice = ""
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
			s.manExpanded = make(map[string]bool)
			s.manPasteDrafts = make(map[string]string)
			s.manGroupDuplicate = make(map[string]string)
			s.manSelectedID = ""
			s.manEditName = ""
			s.manEditRaw = ""
			s.manPasteDraft = ""
			s.manNameErr = ""
			s.manDialogErr = ""
			s.manSearch = ""
			if len(groups) > 0 {
				s.selectManGroup(groups[0])
			}
			s.bumpCatalogEpoch()
			s.manTransferNotice = fmt.Sprintf(s.tr("已匯入 %d 個組別。", "Imported %d group(s)."), len(groups))
		})
	})
}

func (s *State) exportManCodes() {
	if s.manBusy || s.manTransferKind != "" {
		return
	}
	s.manTransferKind = "export"
	s.manErr = ""
	s.manMsg = ""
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
			s.manTransferNotice = s.tr("已匯出商品代碼目錄：", "Exported item code catalog: ") + res.Path
		})
	})
}
