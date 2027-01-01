package nativeui

import (
	"fmt"
	"strings"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/egoist/mygo/ui"
)

func (s *State) renderAccountsPage(c *ui.Context, p *palette) {
	busy := s.accountWorkflowBusy()
	addDisabled := busy || s.profilesLoading || (s.profilesErr != "" && len(s.profiles) == 0)

	ui.Scroll(c).Fill().Padding(20, 28, 32, 28).Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).MaxWidth(960).FillWidth().Gap(14).Children(func() {
				ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Text(c, fmt.Sprintf("%d %s", len(s.profiles), s.tr("個帳號", "accounts"))).FontSize(13).TextColor(p.muted).NoWrap()
					ui.Spacer(c)
					if primaryButton(c, p, s.tr("新增帳號", "Add account"), iconPlus, addDisabled).Clicked() {
						s.openAccountModal(nil)
					}
				})

				if s.profilesErr != "" && len(s.profiles) > 0 {
					noticeBannerTone(c, p, p.bad, iconAlert, s.profilesErr)
				}
				if s.accountsErr != "" {
					noticeBannerTone(c, p, p.bad, iconAlert, s.accountsErr)
				}
				if s.accountsMsg != "" {
					noticeBannerTone(c, p, p.good, iconCheck, s.accountsMsg)
				}

				if s.profilesLoading && len(s.profiles) == 0 {
					surfaceCard(c, p).FillWidth().Padding(40, 24, 40, 24).Center().Gap(10).Children(func() {
						ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
							ui.Spinner(c)
							ui.Text(c, s.tr("載入中…", "Loading…")).FontSize(14).TextColor(p.muted)
						})
					})
					return
				}

				if s.profilesErr != "" && len(s.profiles) == 0 {
					surfaceCard(c, p).FillWidth().Padding(40, 24, 40, 24).Center().Gap(10).Children(func() {
						ui.Icon(c, iconAlert).Size(24, 24).TextColor(p.bad.ink)
						ui.Text(c, s.tr("無法載入帳號清單", "Failed to load account profiles")).FontSize(16).Bold().TextColor(p.ink)
						ui.Text(c, s.profilesErr).FontSize(13).TextColor(p.muted).TextAlign(ui.Center)
						if softButton(c, p, s.tr("重試", "Retry"), iconRefresh, false).Clicked() {
							s.refreshProfiles()
						}
					})
					return
				}

				if len(s.profiles) == 0 {
					surfaceCard(c, p).FillWidth().Padding(48, 24, 48, 24).Center().Gap(10).Children(func() {
						ui.Icon(c, iconAccounts).Size(28, 28).TextColor(p.muted.Alpha(0.75))
						ui.Text(c, s.tr("尚未建立帳號", "No account profiles yet")).FontSize(16).Bold().TextColor(p.ink)
						ui.Text(c, s.tr("銷售分析與 Excel 填表都需要至少一組已啟用的帳號。", "Sales analysis and Excel fill need at least one enabled account.")).FontSize(13).TextColor(p.muted).TextAlign(ui.Center)
						if primaryButton(c, p, s.tr("新增帳號", "Add account"), iconPlus, busy).Clicked() {
							s.openAccountModal(nil)
						}
					})
					return
				}

				for i, prof := range s.profiles {
					idx := i
					pr := prof
					isTesting := s.accountTestingID == pr.ID
					isEnablePending := s.accountEnablePendingID == pr.ID
					testState := s.accountTestResults[pr.ID]
					badgeKind, badgeLabel := profileTestBadge(s.settings.Locale, testState, isTesting)
					testTone := tone{p.field, p.muted, p.muted}
					switch badgeKind {
					case "success":
						testTone = p.good
					case "failed":
						testTone = p.bad
					case "testing":
						testTone = p.info
					}

					cardBg := p.card
					cardBorder := p.line
					if !pr.Enabled {
						cardBg = p.panelInset.Mix(p.card, 0.45)
						cardBorder = p.subtleLine
					}

					surfaceCard(c.Key("prof-"+pr.ID), p).FillWidth().Padding(14, 18, 14, 18).Background(cardBg).Border(1, cardBorder).Children(func() {
						ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Center).Wrap().Children(func() {
							// Quiet priority index
							idxColor := p.muted
							if pr.Enabled {
								idxColor = p.ink
							}
							ui.Text(c, fmt.Sprintf("%d", idx+1)).FontSize(13).FontWeight(600).TextColor(idxColor).Width(20).TextAlign(ui.Center).Shrink(0).FontFeatures("tnum")

							ui.Column(c).Grow(1).MinWidth(180).Gap(4).Children(func() {
								ui.Row(c).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
									nameColor := p.ink
									if !pr.Enabled {
										nameColor = p.body
									}
									ui.Text(c, pr.DisplayName).FontSize(14.5).Bold().TextColor(nameColor).SingleLine()
									if pr.Enabled {
										inlineStatusDot(c, p.good.dot, p.good.ink, s.tr("已啟用", "Enabled"))
									} else {
										inlineStatusDot(c, p.muted.Alpha(0.5), p.muted, s.tr("已停用", "Disabled"))
									}
								})
								ui.Row(c).Gap(14).AlignItems(ui.Center).Wrap().Children(func() {
									if pr.HasCredentials {
										inlineStatusDot(c, p.info.dot, p.muted, s.tr("認證已儲存", "Credentials stored"))
									} else {
										inlineStatusDot(c, p.warn.dot, p.warn.ink, s.tr("缺少認證", "Credentials missing"))
									}
									inlineStatusDot(c, testTone.dot, testTone.ink, badgeLabel)
									if testState.Status == "success" && testState.StoreCount > 0 {
										ui.Text(c, fmt.Sprintf("%d %s", testState.StoreCount, s.tr("間授權門店", "stores"))).FontSize(12).TextColor(p.muted).NoWrap()
									} else if testState.Status == "failed" && strings.TrimSpace(testState.Message) != "" {
										ui.Text(c, testState.Message).FontSize(12).TextColor(p.bad.ink).SingleLine()
									}
								})
								if !pr.HasCredentials && !pr.Enabled {
									ui.Text(c, s.tr("請先編輯並儲存帳號與密碼，測試成功後即可啟用。", "Edit and save credentials first; test successfully to enable.")).FontSize(12).TextColor(p.muted).SingleLine()
								}
							})

							ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
								ui.Row(c).Gap(2).AlignItems(ui.Center).Shrink(0).Children(func() {
									if iconActionButton(c.Key("up-"+pr.ID), p, s.tr("上移", "Move up"), iconArrowUp, busy || idx == 0).Clicked() {
										s.moveProfile(idx, idx-1)
									}
									if iconActionButton(c.Key("dn-"+pr.ID), p, s.tr("下移", "Move down"), iconArrowDown, busy || idx == len(s.profiles)-1).Clicked() {
										s.moveProfile(idx, idx+1)
									}
								})

								enabled := pr.Enabled
								sw := ui.Switch(c.Key("en-"+pr.ID), &enabled).
									Label(pr.DisplayName).
									Disabled(!canToggleProfileEnabled(pr, busy) || isEnablePending)
								if !pr.HasCredentials && !pr.Enabled {
									sw.Tooltip(s.tr("請先編輯並儲存帳號與密碼", "Edit and save the account and password first"))
								}
								if sw.Changed() {
									s.setProfileEnabled(pr.ID, enabled)
								}

								testLabel := profileTestButtonLabel(s.settings.Locale, pr, isTesting)
								testBtn := softButton(c.Key("test-"+pr.ID), p, testLabel, iconShield, busy || !pr.HasCredentials)
								if !pr.HasCredentials {
									testBtn.Tooltip(s.tr("請先編輯並儲存帳號與密碼", "Edit and save the account and password first"))
								}
								if testBtn.Clicked() {
									s.testProfile(pr)
								}

								if isTesting {
									cancelDisabled := s.accountTestOpID == "" || s.accountCancellingTest
									if ghostButton(c.Key("cancel-test-"+pr.ID), p, s.tr("取消測試", "Cancel test"), iconStop, cancelDisabled).Clicked() {
										s.cancelAccountTest()
									}
								}

								if softButton(c.Key("edit-"+pr.ID), p, s.tr("編輯", "Edit"), iconEdit, busy).Clicked() {
									cp := pr
									s.openAccountModal(&cp)
								}
								delBtn := pressable(ui.ButtonBase(c.Key("del-"+pr.ID)), 0.92).
									Label(s.tr("刪除", "Delete")).
									Tooltip(s.tr("刪除帳號", "Delete account")).
									Disabled(busy).
									Height(32).
									PaddingX(10).
									Gap(5).
									Radius(16).
									Center().
									Shrink(0)
								dhov := progress(delBtn, "hover", delBtn.Hovered() && !busy, fadeMotion)
								delFg := p.muted.Mix(p.bad.ink, dhov)
								if busy {
									delFg = p.muted.Alpha(0.75)
								}
								delBtn.Background(p.bad.background.Alpha(dhov * 0.9)).Children(func() {
									ui.Icon(c, iconTrash).Size(14, 14).TextColor(delFg)
									ui.Text(c, s.tr("刪除", "Delete")).FontSize(12.5).FontWeight(500).TextColor(delFg).NoWrap()
								})
								if delBtn.Clicked() {
									s.openAccountDelete(pr)
								}
							})
						})
					})
				}
			})
		})
	})
}

func (s *State) renderAccountModal(c *ui.Context, p *palette) {
	if !s.accountModalOpen {
		return
	}
	locked := accountActivationLocked(s.accountEditingProfile, s.accountLogin, s.accountPassword)
	modal := ui.Modal(c, &s.accountModalOpen, func() {
		form := ui.Column(c).Width(460).Gap(14).Padding(6)
		if form.Shortcut(0, ui.KeyEnter) && !s.accountSaving {
			s.saveAccount()
		}
		form.Children(func() {
			title := s.tr("新增帳號設定檔", "Add account profile")
			if s.accountEditingProfile != nil {
				title = s.tr("編輯帳號設定檔", "Edit account profile")
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, title).FontSize(18).Bold().TextColor(p.ink).Grow(1)
				if ghostButton(c.Key("acc-close"), p, s.tr("關閉", "Close"), nil, s.accountSaving).Height(30).Clicked() {
					s.closeAccountModal()
				}
			})

			if s.accountDialogErr != "" {
				noticeBannerTone(c, p, p.bad, iconAlert, s.accountDialogErr)
			}

			ui.Column(c).FillWidth().Gap(5).Children(func() {
				ui.Text(c, s.tr("顯示名稱", "Display name")).FontSize(13).FontWeight(500).TextColor(p.body)
				ui.TextInput(c.Key("acc-name"), &s.accountDisplayName).
					Placeholder(s.tr("例如：主帳號 / 北區", "e.g. Main / North")).
					FillWidth().AutoFocus().Disabled(s.accountSaving)
				if s.accountFormErrs.DisplayName != "" {
					ui.Text(c, s.accountFormErrs.DisplayName).FontSize(12).TextColor(p.bad.ink)
				}
			})

			ui.Column(c).FillWidth().Gap(5).Children(func() {
				accLabel := s.tr("帳號", "Account")
				accPlaceholder := s.tr("輸入 RTA 登入帳號", "Enter RTA login account")
				if s.accountEditingProfile != nil {
					accLabel = s.tr("新帳號（留空表示不變）", "New account (leave blank to keep current)")
					accPlaceholder = s.tr("留空保留原帳號", "Leave blank to keep existing")
				}
				ui.Text(c, accLabel).FontSize(13).FontWeight(500).TextColor(p.body)
				ui.TextInput(c.Key("acc-login"), &s.accountLogin).
					Placeholder(accPlaceholder).
					FillWidth().Disabled(s.accountSaving)
				if s.accountFormErrs.Account != "" {
					ui.Text(c, s.accountFormErrs.Account).FontSize(12).TextColor(p.bad.ink)
				}
			})

			ui.Column(c).FillWidth().Gap(5).Children(func() {
				passLabel := s.tr("密碼", "Password")
				passPlaceholder := s.tr("輸入 RTA 密碼", "Enter RTA password")
				if s.accountEditingProfile != nil {
					passLabel = s.tr("新密碼（留空表示不變）", "New password (leave blank to keep current)")
					passPlaceholder = s.tr("留空保留原密碼", "Leave blank to keep existing")
				}
				ui.Text(c, passLabel).FontSize(13).FontWeight(500).TextColor(p.body)
				ui.TextInput(c.Key("acc-pass"), &s.accountPassword).
					Password().Placeholder(passPlaceholder).
					FillWidth().Disabled(s.accountSaving)
				if s.accountFormErrs.Password != "" {
					ui.Text(c, s.accountFormErrs.Password).FontSize(12).TextColor(p.bad.ink)
				}
			})

			ui.Column(c).FillWidth().Padding(10, 12, 10, 12).Radius(10).Background(p.field).Border(1, p.line).Gap(4).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, s.tr("啟用此帳號", "Enabled")).FontSize(13.5).FontWeight(600).TextColor(p.body).Grow(1)
					val := s.accountEnabled
					if locked {
						val = false
					}
					sw := ui.Switch(c.Key("acc-enabled"), &val).Label(s.tr("已啟用", "Enabled")).Disabled(s.accountSaving || locked)
					if sw.Changed() && !locked {
						s.accountEnabled = val
					}
				})
				if locked {
					ui.Text(c, s.tr("新增或變更憑證後將以停用狀態儲存，請先測試登入成功後再啟用。", "New or credential-changed profiles are saved disabled. Test sign-in before enabling.")).FontSize(12).TextColor(p.muted)
				}
			})

			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Margin(4, 0, 0, 0).Children(func() {
				if softButton(c, p, s.tr("取消", "Cancel"), nil, s.accountSaving).Clicked() {
					s.closeAccountModal()
				}
				saveLabel := s.tr("儲存", "Save")
				if s.accountSaving {
					saveLabel = s.tr("儲存中…", "Saving…")
				}
				if primaryButton(c, p, saveLabel, iconCheck, s.accountSaving).Clicked() {
					s.saveAccount()
				}
			})
		})
	})
	if modal.Dismissed() {
		if s.accountSaving {
			s.accountModalOpen = true
		} else {
			s.clearAccountModalFields()
		}
	}
}

func (s *State) renderAccountDeleteDialog(c *ui.Context, p *palette) {
	if !s.accountDeleteDialog {
		return
	}
	modal := ui.Modal(c, &s.accountDeleteDialog, func() {
		ui.Column(c).Width(420).Gap(14).Padding(6).Children(func() {
			ui.Text(c, s.tr("刪除帳號設定檔？", "Delete account profile?")).FontSize(17).Bold().TextColor(p.ink)
			ui.Text(c, fmt.Sprintf(
				s.tr("將刪除「%s」及其安全儲存的認證。這個動作無法復原。", "This deletes “%s” and its securely stored credentials. This action cannot be undone."),
				s.accountDeleteName,
			)).FontSize(13.5).TextColor(p.body)
			if s.accountDialogErr != "" {
				noticeBannerTone(c, p, p.bad, iconAlert, s.accountDialogErr)
			}
			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Margin(4, 0, 0, 0).Children(func() {
				if softButton(c, p, s.tr("取消", "Cancel"), nil, s.accountDeletingBusy).Clicked() {
					s.closeAccountDelete()
				}
				delLabel := s.tr("刪除", "Delete")
				if s.accountDeletingBusy {
					delLabel = s.tr("刪除中…", "Deleting…")
				}
				if dangerButton(c, p, delLabel, iconTrash, s.accountDeletingBusy).Clicked() {
					s.deleteAccount(s.accountDeleteID)
				}
			})
		})
	})
	if modal.Dismissed() {
		if s.accountDeletingBusy {
			s.accountDeleteDialog = true
		} else {
			s.accountDialogErr = ""
			s.accountDeletingProfile = nil
		}
	}
}

func (s *State) openAccountModal(prof *desktop.Profile) {
	if s.accountWorkflowBusy() {
		return
	}
	s.accountsErr = ""
	s.accountsMsg = ""
	s.accountDialogErr = ""
	s.accountFormErrs = accountFormErrors{}
	if prof == nil {
		s.accountEditingProfile = nil
		s.accountEditID = ""
		s.accountDisplayName = ""
		s.accountLogin = ""
		s.accountPassword = ""
		s.accountEnabled = false
	} else {
		cp := *prof
		s.accountEditingProfile = &cp
		s.accountEditID = cp.ID
		s.accountDisplayName = cp.DisplayName
		s.accountLogin = ""
		s.accountPassword = ""
		s.accountEnabled = cp.Enabled
	}
	s.accountModalOpen = true
}

func (s *State) clearAccountModalFields() {
	s.accountEditingProfile = nil
	s.accountEditID = ""
	s.accountDisplayName = ""
	s.accountLogin = ""
	s.accountPassword = ""
	s.accountEnabled = false
	s.accountDialogErr = ""
	s.accountFormErrs = accountFormErrors{}
}

func (s *State) closeAccountModal() {
	if s.accountSaving {
		return
	}
	s.accountModalOpen = false
	s.clearAccountModalFields()
}

func (s *State) openAccountDelete(prof desktop.Profile) {
	if s.accountWorkflowBusy() {
		return
	}
	s.accountsErr = ""
	s.accountsMsg = ""
	s.accountDialogErr = ""
	cp := prof
	s.accountDeletingProfile = &cp
	s.accountDeleteID = prof.ID
	s.accountDeleteName = prof.DisplayName
	s.accountDeleteDialog = true
}

func (s *State) closeAccountDelete() {
	if s.accountDeletingBusy {
		return
	}
	s.accountDeleteDialog = false
	s.accountDeletingProfile = nil
	s.accountDeleteID = ""
	s.accountDeleteName = ""
	s.accountDialogErr = ""
}

func (s *State) saveAccount() {
	if s.accountSaving {
		return
	}
	errs := validateAccountForm(s.settings.Locale, s.accountEditingProfile, s.accountDisplayName, s.accountLogin, s.accountPassword)
	s.accountFormErrs = errs
	if errs.HasAny() {
		return
	}
	credsChanged := accountCredentialsChanged(s.accountEditingProfile, s.accountLogin, s.accountPassword)
	enabled := s.accountEnabled
	if credsChanged {
		enabled = false
	}
	req := desktop.ProfileUpsertRequest{
		ID:          s.accountEditID,
		DisplayName: strings.TrimSpace(s.accountDisplayName),
		Account:     strings.TrimSpace(s.accountLogin),
		Password:    s.accountPassword,
		Enabled:     enabled,
	}
	isEdit := s.accountEditingProfile != nil
	s.accountSaving = true
	s.syncAccountsBusy()
	s.accountsErr = ""
	s.accountsMsg = ""
	s.accountDialogErr = ""
	s.runAsync(func() {
		saved, err := s.app.CreateOrUpdateProfile(req)
		s.update(func() {
			s.accountSaving = false
			s.syncAccountsBusy()
			if err != nil {
				s.accountDialogErr = formatBackendError(s.settings.Locale, err)
				return
			}
			if isEdit {
				updated := make([]desktop.Profile, 0, len(s.profiles))
				found := false
				for _, cur := range s.profiles {
					if cur.ID == saved.ID {
						updated = append(updated, saved)
						found = true
					} else {
						updated = append(updated, cur)
					}
				}
				if !found {
					updated = append(updated, saved)
				}
				s.profiles = sortProfilesByPriority(updated)
			} else {
				s.profiles = sortProfilesByPriority(append(s.profiles, saved))
			}
			if credsChanged {
				delete(s.accountTestResults, saved.ID)
			}
			s.bumpCatalogEpoch()
			s.closeAccountModal()
			s.accountsMsg = s.tr("帳號已儲存", "Account saved")
			s.toast(s.tr("帳號已儲存", "Account saved"))
		})
	})
}

func (s *State) setProfileEnabled(id string, enabled bool) {
	if s.accountWorkflowBusy() {
		return
	}
	previous := append([]desktop.Profile(nil), s.profiles...)
	for i := range s.profiles {
		if s.profiles[i].ID == id {
			s.profiles[i].Enabled = enabled
			break
		}
	}
	s.accountEnablePendingID = id
	s.syncAccountsBusy()
	s.accountsErr = ""
	s.accountsMsg = ""
	s.runAsync(func() {
		updated, err := s.app.Enable(desktop.EnableProfileRequest{ProfileID: id, Enabled: enabled})
		s.update(func() {
			s.accountEnablePendingID = ""
			s.syncAccountsBusy()
			if err != nil {
				s.profiles = previous
				s.accountsErr = formatBackendError(s.settings.Locale, err)
				return
			}
			for i := range s.profiles {
				if s.profiles[i].ID == updated.ID {
					s.profiles[i] = updated
					break
				}
			}
			s.bumpCatalogEpoch()
		})
	})
}

func (s *State) moveProfile(from, to int) {
	if s.accountWorkflowBusy() || from < 0 || to < 0 || from >= len(s.profiles) || to >= len(s.profiles) {
		return
	}
	previous := append([]desktop.Profile(nil), s.profiles...)
	reordered := append([]desktop.Profile(nil), s.profiles...)
	reordered[from], reordered[to] = reordered[to], reordered[from]
	s.profiles = normalizeProfilePriorities(reordered)
	ids := make([]string, len(s.profiles))
	for i, pr := range s.profiles {
		ids[i] = pr.ID
	}
	s.accountReorderBusy = true
	s.syncAccountsBusy()
	s.accountsErr = ""
	s.accountsMsg = ""
	s.runAsync(func() {
		profiles, err := s.app.Reorder(desktop.ReorderProfilesRequest{ProfileIDs: ids})
		s.update(func() {
			s.accountReorderBusy = false
			s.syncAccountsBusy()
			if err != nil {
				s.profiles = previous
				s.accountsErr = formatBackendError(s.settings.Locale, err)
				return
			}
			s.profiles = sortProfilesByPriority(profiles)
			s.bumpCatalogEpoch()
		})
	})
}

func (s *State) testProfile(prof desktop.Profile) {
	if s.accountWorkflowBusy() || !prof.HasCredentials {
		return
	}
	s.accountTestingID = prof.ID
	s.accountTestOpID = ""
	s.accountCancellingTest = false
	s.accountTestResults[prof.ID] = profileTestState{Status: "testing"}
	s.syncAccountsBusy()
	s.accountsErr = ""
	s.accountsMsg = ""
	s.runAsync(func() {
		res, err := s.app.TestProfile(desktop.TestProfileRequest{ProfileID: prof.ID})
		var enabledProf *desktop.Profile
		var enableErr error
		if err == nil && (res.OK || res.Success) && !prof.Enabled {
			if up, eErr := s.app.Enable(desktop.EnableProfileRequest{ProfileID: prof.ID, Enabled: true}); eErr == nil {
				enabledProf = &up
			} else {
				enableErr = eErr
			}
		}
		s.update(func() {
			wasCancelling := s.accountCancellingTest
			s.accountTestingID = ""
			s.accountTestOpID = ""
			s.accountCancellingTest = false
			s.syncAccountsBusy()
			if err != nil {
				if wasCancelling || isCancelledError(err) {
					delete(s.accountTestResults, prof.ID)
					return
				}
				msg := formatBackendError(s.settings.Locale, err)
				s.accountTestResults[prof.ID] = profileTestState{Status: "failed", Message: msg}
				s.accountsErr = msg
				return
			}
			if res.OK || res.Success {
				s.accountTestResults[prof.ID] = profileTestState{Status: "success", StoreCount: res.StoreCount}
				if enabledProf != nil {
					for i := range s.profiles {
						if s.profiles[i].ID == enabledProf.ID {
							s.profiles[i] = *enabledProf
							break
						}
					}
					s.bumpCatalogEpoch()
					s.accountsMsg = fmt.Sprintf("%s (%d %s)", s.tr("登入成功並已啟用", "Sign-in succeeded and profile enabled"), res.StoreCount, s.tr("間授權門店", "authorized stores"))
				} else {
					s.accountsMsg = fmt.Sprintf("%s (%d %s)", s.tr("連線測試成功", "Connection test succeeded"), res.StoreCount, s.tr("間授權門店", "authorized stores"))
				}
				if enableErr != nil {
					s.accountsErr = formatBackendError(s.settings.Locale, enableErr)
				}
			} else {
				fallback := s.tr("連線測試失敗", "Connection test failed")
				msg := strings.TrimSpace(res.Message)
				if msg == "" {
					msg = fallback
				} else if code := classifyBackendErrorCode(msg); code != "backend_error" {
					msg, _ = localizedErrorByCode(s.settings.Locale, code)
				}
				s.accountTestResults[prof.ID] = profileTestState{Status: "failed", Message: msg}
				s.accountsErr = msg
			}
		})
	})
}

func (s *State) cancelAccountTest() {
	if s.accountTestingID == "" || s.accountTestOpID == "" || s.accountCancellingTest {
		return
	}
	opID := s.accountTestOpID
	s.accountCancellingTest = true
	s.runAsync(func() {
		err := s.app.Cancel(desktop.OperationRequest{OperationID: opID})
		if err != nil {
			s.update(func() {
				s.accountCancellingTest = false
				if !isCancelledError(err) {
					s.accountsErr = formatBackendError(s.settings.Locale, err)
				}
			})
		}
	})
}

func (s *State) deleteAccount(id string) {
	if id == "" || s.accountDeletingBusy {
		return
	}
	s.accountDeletingBusy = true
	s.syncAccountsBusy()
	s.accountsErr = ""
	s.accountsMsg = ""
	s.accountDialogErr = ""
	s.runAsync(func() {
		err := s.app.DeleteProfile(desktop.ProfileIDRequest{ProfileID: id})
		s.update(func() {
			s.accountDeletingBusy = false
			s.syncAccountsBusy()
			if err != nil {
				s.accountDialogErr = formatBackendError(s.settings.Locale, err)
				return
			}
			remaining := make([]desktop.Profile, 0, len(s.profiles))
			for _, pr := range s.profiles {
				if pr.ID != id {
					remaining = append(remaining, pr)
				}
			}
			s.profiles = normalizeProfilePriorities(remaining)
			delete(s.accountTestResults, id)
			s.bumpCatalogEpoch()
			s.closeAccountDelete()
			s.toast(s.tr("帳號已刪除", "Account deleted"))
		})
	})
}
