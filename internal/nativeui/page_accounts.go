package nativeui

import (
	"fmt"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/egoist/mygo/ui"
)

func (s *State) renderAccountsPage(c *ui.Context, p *palette) {
	ui.Scroll(c).Fill().Padding(24, 28, 32, 28).Children(func() {
		ui.Column(c).MaxWidth(920).FillWidth().Gap(16).Children(func() {
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
				countPill(c, p, fmt.Sprintf("%d %s", len(s.profiles), s.tr("個帳號", "accounts")), false)
				ui.Spacer(c)
				if primaryButton(c, p, s.tr("新增帳號", "Add account"), iconPlus, s.accountsBusy).Clicked() {
					s.openAccountModal(nil)
				}
			})

			if s.profilesErr != "" {
				noticeBannerTone(c, p, p.bad, iconAlert, s.profilesErr)
			}
			if s.accountsErr != "" {
				noticeBannerTone(c, p, p.bad, iconAlert, s.accountsErr)
			}
			if s.accountsMsg != "" {
				noticeBannerTone(c, p, p.good, iconCheck, s.accountsMsg)
			}

			if len(s.profiles) == 0 {
				emptyState(c, p, iconAccounts,
					s.tr("尚未設定任何 RTA 帳號", "No RTA accounts configured yet"),
					s.tr("點擊右上角「新增帳號」以開始使用。", "Click Add account above to get started."),
				)
				return
			}

			for i, prof := range s.profiles {
				idx := i
				pr := prof
				surfaceCard(c.Key("prof-"+pr.ID), p).FillWidth().Padding(16, 20, 16, 20).Children(func() {
					ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Center).Children(func() {
						// Priority circle badge
						badgeBg := p.field
						badgeInk := p.muted
						if pr.Enabled {
							badgeBg = p.navActive
							badgeInk = p.accentInk
						}
						ui.Box(c).Size(36, 36).Radius(18).Background(badgeBg).Center().Shrink(0).Children(func() {
							ui.Text(c, fmt.Sprintf("#%d", idx+1)).FontSize(13).Bold().TextColor(badgeInk)
						})

						ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
							ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
								ui.Text(c, pr.DisplayName).FontSize(15).Bold().TextColor(p.ink).SingleLine()
								if pr.HasCredentials {
									statusPill(c, p.good, s.tr("已儲存憑證", "Credentials saved"))
								} else {
									statusPill(c, p.warn, s.tr("尚未設定密碼", "No password set"))
								}
							})
							stateLabel := s.tr("停用中", "Disabled")
							if pr.Enabled {
								stateLabel = s.tr("已啟用，參與查詢路由", "Enabled for query routing")
							}
							ui.Text(c, stateLabel).FontSize(12.5).TextColor(p.muted).SingleLine()
						})

						enabled := pr.Enabled
						if ui.Switch(c.Key("en-"+pr.ID), &enabled).Label(pr.DisplayName).Disabled(s.accountsBusy).Changed() {
							s.setProfileEnabled(pr.ID, enabled)
						}
						ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
							if iconActionButton(c.Key("up-"+pr.ID), p, s.tr("上移", "Up"), iconArrowUp, idx == 0 || s.accountsBusy).Clicked() {
								s.moveProfile(idx, idx-1)
							}
							if iconActionButton(c.Key("dn-"+pr.ID), p, s.tr("下移", "Down"), iconArrowDown, idx == len(s.profiles)-1 || s.accountsBusy).Clicked() {
								s.moveProfile(idx, idx+1)
							}
						})
						if softButton(c.Key("test-"+pr.ID), p, s.tr("測試登入", "Test"), iconShield, s.accountsBusy).Clicked() {
							s.testProfile(pr.ID)
						}
						if softButton(c.Key("edit-"+pr.ID), p, s.tr("編輯", "Edit"), iconEdit, s.accountsBusy).Clicked() {
							cp := pr
							s.openAccountModal(&cp)
						}
						if dangerButton(c.Key("del-"+pr.ID), p, s.tr("刪除", "Delete"), iconTrash, s.accountsBusy).Clicked() {
							s.accountDeleteID = pr.ID
							s.accountDeleteName = pr.DisplayName
							s.accountDeleteDialog = true
						}
					})
				})
			}
		})
	})
}

func (s *State) renderAccountModal(c *ui.Context, p *palette) {
	if !s.accountModalOpen {
		return
	}
	ui.Modal(c, &s.accountModalOpen, func() {
		ui.Column(c).Width(440).Gap(14).Padding(4).Children(func() {
			title := s.tr("新增帳號", "Add account")
			if s.accountEditID != "" {
				title = s.tr("編輯帳號", "Edit account")
			}
			ui.Text(c, title).FontSize(18).Bold().TextColor(p.ink)

			ui.Column(c).FillWidth().Gap(6).Children(func() {
				ui.Text(c, s.tr("顯示名稱", "Display name")).FontSize(13).FontWeight(500).TextColor(p.body)
				ui.TextInput(c.Key("acc-name"), &s.accountDisplayName).Placeholder(s.tr("例如：主帳號 / 北區", "e.g. Main / North")).FillWidth().AutoFocus()
			})

			ui.Column(c).FillWidth().Gap(6).Children(func() {
				ui.Text(c, s.tr("RTA 帳號", "RTA account")).FontSize(13).FontWeight(500).TextColor(p.body)
				ui.TextInput(c.Key("acc-login"), &s.accountLogin).Placeholder(s.tr("留空則保留原帳號（編輯時）", "Leave blank to keep existing when editing")).FillWidth()
			})

			ui.Column(c).FillWidth().Gap(6).Children(func() {
				ui.Text(c, s.tr("密碼", "Password")).FontSize(13).FontWeight(500).TextColor(p.body)
				ui.TextInput(c.Key("acc-pass"), &s.accountPassword).Password().Placeholder(s.tr("留空則保留原密碼（編輯時）", "Leave blank to keep existing when editing")).FillWidth()
			})

			ui.Checkbox(c, &s.accountEnabled, s.tr("啟用此帳號", "Enable this account"))

			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Margin(4, 0, 0, 0).Children(func() {
				if softButton(c, p, s.tr("取消", "Cancel"), nil, false).Clicked() {
					s.accountModalOpen = false
				}
				if primaryButton(c, p, s.tr("儲存", "Save"), iconCheck, false).Clicked() {
					s.saveAccount()
				}
			})
		})
	})
}

func (s *State) renderAccountDeleteDialog(c *ui.Context) {
	if !s.accountDeleteDialog {
		return
	}
	btn := ui.AlertDialog(c, &s.accountDeleteDialog,
		s.tr("刪除帳號？", "Delete account?"),
		fmt.Sprintf("%s %s", s.tr("這將會一併刪除其憑證：", "This will also remove saved credentials for:"), s.accountDeleteName),
		s.tr("取消", "Cancel"),
		s.tr("刪除", "Delete"),
	)
	if btn == 1 {
		s.deleteAccount(s.accountDeleteID)
	}
}

func (s *State) openAccountModal(p *desktop.Profile) {
	s.accountsErr = ""
	s.accountsMsg = ""
	if p == nil {
		s.accountEditID = ""
		s.accountDisplayName = ""
		s.accountLogin = ""
		s.accountPassword = ""
		s.accountEnabled = true
	} else {
		s.accountEditID = p.ID
		s.accountDisplayName = p.DisplayName
		s.accountLogin = ""
		s.accountPassword = ""
		s.accountEnabled = p.Enabled
	}
	s.accountModalOpen = true
}

func (s *State) saveAccount() {
	req := desktop.ProfileUpsertRequest{
		ID:          s.accountEditID,
		DisplayName: s.accountDisplayName,
		Account:     s.accountLogin,
		Password:    s.accountPassword,
		Enabled:     s.accountEnabled,
	}
	s.accountModalOpen = false
	s.accountsBusy = true
	s.accountsErr = ""
	s.runAsync(func() {
		_, err := s.app.CreateOrUpdateProfile(req)
		profiles, _ := s.app.ListProfiles()
		s.update(func() {
			s.accountsBusy = false
			if err != nil {
				s.accountsErr = err.Error()
				return
			}
			s.profiles = profiles
			s.accountsMsg = s.tr("帳號已儲存", "Account saved")
			s.toast(s.tr("帳號已儲存", "Account saved"))
		})
	})
}

func (s *State) setProfileEnabled(id string, enabled bool) {
	s.accountsBusy = true
	s.runAsync(func() {
		_, err := s.app.Enable(desktop.EnableProfileRequest{ProfileID: id, Enabled: enabled})
		profiles, _ := s.app.ListProfiles()
		s.update(func() {
			s.accountsBusy = false
			if err != nil {
				s.accountsErr = err.Error()
				return
			}
			s.profiles = profiles
		})
	})
}

func (s *State) moveProfile(from, to int) {
	if from < 0 || to < 0 || from >= len(s.profiles) || to >= len(s.profiles) {
		return
	}
	ids := make([]string, len(s.profiles))
	for i, p := range s.profiles {
		ids[i] = p.ID
	}
	ids[from], ids[to] = ids[to], ids[from]
	s.accountsBusy = true
	s.runAsync(func() {
		profiles, err := s.app.Reorder(desktop.ReorderProfilesRequest{ProfileIDs: ids})
		s.update(func() {
			s.accountsBusy = false
			if err != nil {
				s.accountsErr = err.Error()
				return
			}
			s.profiles = profiles
		})
	})
}

func (s *State) testProfile(id string) {
	s.accountsBusy = true
	s.accountsErr = ""
	s.accountsMsg = s.tr("正在測試登入並辨識驗證碼…", "Testing login and captcha…")
	s.runAsync(func() {
		res, err := s.app.TestProfile(desktop.TestProfileRequest{ProfileID: id})
		s.update(func() {
			s.accountsBusy = false
			if err != nil {
				s.accountsErr = err.Error()
				s.accountsMsg = ""
				return
			}
			if res.OK {
				s.accountsMsg = fmt.Sprintf("%s (%d %s)", s.tr("登入成功", "Sign-in succeeded"), res.StoreCount, s.tr("間授權門店", "authorized stores"))
			} else {
				s.accountsErr = res.Message
				s.accountsMsg = ""
			}
		})
	})
}

func (s *State) deleteAccount(id string) {
	s.accountsBusy = true
	s.accountsErr = ""
	s.runAsync(func() {
		err := s.app.DeleteProfile(desktop.ProfileIDRequest{ProfileID: id})
		profiles, _ := s.app.ListProfiles()
		s.update(func() {
			s.accountsBusy = false
			if err != nil {
				s.accountsErr = err.Error()
				return
			}
			s.profiles = profiles
			s.toast(s.tr("帳號已刪除", "Account deleted"))
		})
	})
}
