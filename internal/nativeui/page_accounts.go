package nativeui

import (
	"fmt"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/egoist/mygo/ui"
)

func (s *State) renderAccountsPage(c *ui.Context, theme *ui.Theme) {
	ui.Scroll(c).Fill().Padding(16).Children(func() {
		ui.Column(c).FillWidth().Gap(12).Children(func() {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Gap(2).Children(func() {
					ui.Text(c, s.tr("RTA 帳號管理", "RTA Accounts")).FontSize(18).Bold()
					ui.Text(c, s.tr("密碼加密儲存於 Windows 認證管理員，清單順序即為查詢優先權。", "Passwords are stored in Windows Credential Manager. List order controls priority.")).FontSize(12).TextColor(theme.TextMuted)
				})
				ui.Spacer(c)
				if ui.PrimaryButton(c, s.tr("新增帳號", "Add account")).Disabled(s.accountsBusy).Clicked() {
					s.openAccountModal(nil)
				}
			})

			if s.profilesErr != "" {
				noticeBanner(c, theme, theme.Danger, s.profilesErr)
			}
			if s.accountsErr != "" {
				noticeBanner(c, theme, theme.Danger, s.accountsErr)
			}
			if s.accountsMsg != "" {
				noticeBanner(c, theme, theme.Success, s.accountsMsg)
			}

			if len(s.profiles) == 0 {
				card(c, theme, func() {
					ui.Text(c, s.tr("尚未設定任何 RTA 帳號", "No RTA accounts configured yet")).Bold()
					ui.Text(c, s.tr("點擊右上角「新增帳號」以開始使用。", "Click Add account above to get started.")).TextColor(theme.TextMuted)
				}).FillWidth()
				return
			}

			for i, p := range s.profiles {
				idx := i
				prof := p
				card(c.Key("prof-"+prof.ID), theme, func() {
					ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Badge(c, fmt.Sprintf("#%d", idx+1))
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, prof.DisplayName).FontSize(14).Bold()
							credText := s.tr("已儲存憑證", "Credentials saved")
							if !prof.HasCredentials {
								credText = s.tr("尚未設定密碼", "No password set")
							}
							ui.Text(c, credText).FontSize(11).TextColor(theme.TextMuted)
						})

						enabled := prof.Enabled
						if ui.Switch(c.Key("en-"+prof.ID), &enabled).Disabled(s.accountsBusy).Changed() {
							s.setProfileEnabled(prof.ID, enabled)
						}
						if ui.Button(c.Key("up-"+prof.ID), s.tr("上移", "Up")).Disabled(idx == 0 || s.accountsBusy).Clicked() {
							s.moveProfile(idx, idx-1)
						}
						if ui.Button(c.Key("dn-"+prof.ID), s.tr("下移", "Down")).Disabled(idx == len(s.profiles)-1 || s.accountsBusy).Clicked() {
							s.moveProfile(idx, idx+1)
						}
						if ui.Button(c.Key("test-"+prof.ID), s.tr("測試登入", "Test")).Disabled(s.accountsBusy).Clicked() {
							s.testProfile(prof.ID)
						}
						if ui.Button(c.Key("edit-"+prof.ID), s.tr("編輯", "Edit")).Disabled(s.accountsBusy).Clicked() {
							cp := prof
							s.openAccountModal(&cp)
						}
						if ui.Button(c.Key("del-"+prof.ID), s.tr("刪除", "Delete")).Disabled(s.accountsBusy).Clicked() {
							s.accountDeleteID = prof.ID
							s.accountDeleteName = prof.DisplayName
							s.accountDeleteDialog = true
						}
					})
				}).FillWidth()
			}
		})
	})
}

func (s *State) renderAccountModal(c *ui.Context, theme *ui.Theme) {
	if !s.accountModalOpen {
		return
	}
	ui.Modal(c, &s.accountModalOpen, func() {
		ui.Column(c).Width(420).Gap(10).Children(func() {
			title := s.tr("新增帳號", "Add account")
			if s.accountEditID != "" {
				title = s.tr("編輯帳號", "Edit account")
			}
			ui.Text(c, title).FontSize(16).Bold()

			ui.Text(c, s.tr("顯示名稱", "Display name")).FontSize(12).TextColor(theme.TextMuted)
			ui.TextInput(c.Key("acc-name"), &s.accountDisplayName).Placeholder(s.tr("例如：主帳號 / 北區", "e.g. Main / North")).AutoFocus()

			ui.Text(c, s.tr("RTA 帳號", "RTA account")).FontSize(12).TextColor(theme.TextMuted)
			ui.TextInput(c.Key("acc-login"), &s.accountLogin).Placeholder(s.tr("留空則保留原帳號（編輯時）", "Leave blank to keep existing when editing"))

			ui.Text(c, s.tr("密碼", "Password")).FontSize(12).TextColor(theme.TextMuted)
			ui.TextInput(c.Key("acc-pass"), &s.accountPassword).Password().Placeholder(s.tr("留空則保留原密碼（編輯時）", "Leave blank to keep existing when editing"))

			ui.Checkbox(c, &s.accountEnabled, s.tr("啟用此帳號", "Enable this account"))

			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
				if ui.Button(c, s.tr("取消", "Cancel")).Clicked() {
					s.accountModalOpen = false
				}
				if ui.PrimaryButton(c, s.tr("儲存", "Save")).Clicked() {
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
