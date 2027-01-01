package nativeui

import (
	"fmt"
	"strings"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/egoist/mygo/ui"
)

func (s *State) syncUpdateBusy() {
	exclusive := s.updateInstalling || (s.updateStatus != nil && updateIsExclusive(s.updateStatus.Phase))
	s.updateBusy = exclusive || s.updateConfirmCandidate != ""
}

func (s *State) syncUpdatePolling() {
	exclusive := s.updateInstalling || (s.updateStatus != nil && updateIsExclusive(s.updateStatus.Phase))
	s.updatePollMu.Lock()
	defer s.updatePollMu.Unlock()
	if exclusive && !s.updatePolling {
		stop := make(chan struct{})
		s.updatePollStop = stop
		s.updatePolling = true
		go s.pollUpdateStatusLoop(stop)
		return
	}
	if !exclusive && s.updatePolling {
		close(s.updatePollStop)
		s.updatePollStop = nil
		s.updatePolling = false
	}
}

func (s *State) stopUpdatePolling() {
	s.updatePollMu.Lock()
	defer s.updatePollMu.Unlock()
	if s.updatePolling && s.updatePollStop != nil {
		close(s.updatePollStop)
		s.updatePollStop = nil
		s.updatePolling = false
	}
}

func (s *State) pollUpdateStatusLoop(stop <-chan struct{}) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			next, err := s.app.GetUpdateStatus()
			if err != nil {
				continue
			}
			s.update(func() {
				cp := next
				s.updateStatus = &cp
				s.syncUpdateBusy()
				s.syncUpdatePolling()
			})
		}
	}
}

func (s *State) refreshUpdateStatus() {
	s.runAsync(func() {
		next, err := s.app.GetUpdateStatus()
		if err != nil {
			return
		}
		s.update(func() {
			cp := next
			s.updateStatus = &cp
			s.syncUpdateBusy()
			s.syncUpdatePolling()
		})
	})
}

func (s *State) checkForUpdate(startup bool) {
	if s.updateChecking || s.updateConfirmCandidate != "" {
		return
	}
	if s.updateInstalling || (s.updateStatus != nil && updateIsExclusive(s.updateStatus.Phase)) {
		return
	}
	s.updateChecking = true
	s.updateErr = ""
	if s.updateStatus != nil {
		cp := *s.updateStatus
		cp.Phase = "checking"
		cp.CandidateID = ""
		cp.AvailableVersion = ""
		cp.ReleaseNotes = ""
		cp.ChangelogVersion = ""
		cp.ChangelogBody = ""
		cp.Error = ""
		cp.ErrorCode = ""
		cp.ErrorPath = ""
		s.updateStatus = &cp
	}
	s.runAsync(func() {
		var next desktop.UpdateStatus
		var err error
		if startup {
			next, err = s.app.CheckForUpdateStartup()
		} else {
			next, err = s.app.CheckForUpdate()
		}
		s.update(func() {
			s.updateChecking = false
			if err != nil {
				if next.CurrentVersion != "" || next.Phase != "" {
					cp := next
					s.updateStatus = &cp
				}
				if !startup {
					s.updateErr = formatBackendError(s.settings.Locale, err)
				}
			} else {
				cp := next
				s.updateStatus = &cp
				s.updateErr = ""
			}
			s.syncUpdateBusy()
			s.syncUpdatePolling()
		})
	})
}

func (s *State) requestInstallUpdate() {
	if s.updateStatus == nil || !s.updateStatus.InstallSupported || s.updateStatus.CandidateID == "" {
		return
	}
	if s.updateChecking || s.updateInstalling || updateIsExclusive(s.updateStatus.Phase) {
		return
	}
	if s.otherPagesBusy() {
		return
	}
	s.updateConfirmCandidate = s.updateStatus.CandidateID
	s.updateDialogNotesExpanded = false
	s.syncUpdateBusy()
}

func (s *State) installUpdateConfirmed() {
	candidateID := s.updateConfirmCandidate
	if candidateID == "" || s.updateInstalling || s.otherPagesBusy() {
		return
	}
	if s.updateStatus != nil && updateIsExclusive(s.updateStatus.Phase) {
		return
	}
	s.updateConfirmCandidate = ""
	s.updateInstalling = true
	s.updateErr = ""
	s.syncUpdateBusy()
	s.syncUpdatePolling()
	s.runAsync(func() {
		err := s.app.InstallUpdate(desktop.InstallUpdateRequest{
			CandidateID: candidateID,
			Confirmed:   true,
		})
		next, sErr := s.app.GetUpdateStatus()
		s.update(func() {
			s.updateInstalling = false
			if err != nil {
				s.updateErr = formatBackendError(s.settings.Locale, err)
			}
			if sErr == nil {
				cp := next
				s.updateStatus = &cp
			}
			s.syncUpdateBusy()
			s.syncUpdatePolling()
		})
	})
}

func (s *State) cancelUpdate() {
	if s.updateStatus != nil && updateCancellationClosed(s.updateStatus.Phase) {
		return
	}
	s.updateErr = ""
	s.runAsync(func() {
		err := s.app.CancelUpdate()
		next, sErr := s.app.GetUpdateStatus()
		s.update(func() {
			if err != nil {
				s.updateErr = formatBackendError(s.settings.Locale, err)
			}
			if sErr == nil {
				cp := next
				s.updateStatus = &cp
			}
			s.syncUpdateBusy()
			s.syncUpdatePolling()
		})
	})
}

func (s *State) activeExportLeaseCount() int {
	s.leaseMu.Lock()
	defer s.leaseMu.Unlock()
	return s.activeExportLeases
}

func (s *State) exportInProgress() bool {
	return s.exportBusy || s.tableActionBusy || s.workflowRunning || s.analysisHistoryBusy || s.activeExportLeaseCount() > 0
}

// acquireExportLease acquires a native export exclusion lease matching Wails
// beginNativeExportLease(). On headless / non-update builds where updates are
// unsupported, it returns ("", nil) so exports still work, while real conflicts
// (update_reserved, local_data_clearing) block the export with an error.
func (s *State) acquireExportLease() (string, error) {
	begin := s.beginLeaseFn
	if begin == nil {
		if s.app == nil {
			return "", nil
		}
		begin = s.app.BeginNativeExportLease
	}
	id, err := begin()
	if err != nil {
		if classifyBackendErrorCode(err.Error()) == "update_unsupported" {
			return "", nil
		}
		return "", err
	}
	s.leaseMu.Lock()
	s.activeExportLeases++
	s.leaseMu.Unlock()
	return id, nil
}

func (s *State) releaseExportLease(id string) {
	if id == "" {
		return
	}
	s.leaseMu.Lock()
	if s.activeExportLeases > 0 {
		s.activeExportLeases--
	}
	s.leaseMu.Unlock()
	end := s.endLeaseFn
	if end == nil {
		if s.app == nil {
			return
		}
		end = s.app.EndNativeExportLease
	}
	_ = end(id)
}

func (s *State) otherPagesBusy() bool {
	return s.analysisBusy || s.excelBusy || s.accountsBusy || s.manBusy || s.exportInProgress()
}

// renderUpdateNotice renders either the full Settings update details card (details=true)
// or the compact global update notice bar above every page (details=false).
func (s *State) renderUpdateNotice(c *ui.Context, p *palette, details bool) {
	st := s.updateStatus
	exclusive := s.updateInstalling || (st != nil && updateIsExclusive(st.Phase))
	hasAvailable := st != nil && strings.TrimSpace(st.AvailableVersion) != ""
	if !details && !hasAvailable && !exclusive {
		return
	}
	currentVersion := "dev"
	if st != nil && strings.TrimSpace(st.CurrentVersion) != "" {
		currentVersion = st.CurrentVersion
	}
	rawErr := s.updateErr
	if rawErr == "" && st != nil {
		rawErr = st.Error
	}
	failureText := updateFailureText(s.settings.Locale, st, rawErr)
	phaseText := ""
	if st != nil {
		phaseText = updateStageText(s.settings.Locale, st.Phase)
	}
	cancellationClosed := st != nil && updateCancellationClosed(st.Phase)

	if !details {
		// Compact global bar above pages
		barTone := p.info
		if failureText != "" && exclusive {
			barTone = p.bad
		}
		ui.Row(c.Key("global-update-notice")).
			FillWidth().
			Padding(10, 24, 10, 24).
			Gap(12).
			AlignItems(ui.Center).
			Background(barTone.background).
			BorderWidth(0, 0, 1, 0).
			BorderColor(barTone.dot.Alpha(0.28)).
			Shrink(0).
			Wrap().
			Children(func() {
				if exclusive {
					ui.Spinner(c)
				} else {
					ui.Icon(c, iconUpdate).Size(16, 16).TextColor(barTone.ink).Shrink(0)
				}
				ui.Column(c).Grow(1).MinWidth(180).Gap(2).Children(func() {
					title := s.tr("免安裝版更新", "Portable updates")
					if hasAvailable && !exclusive {
						title = fmt.Sprintf("%s: %s", s.tr("有新版本", "New version available"), st.AvailableVersion)
					} else if phaseText != "" {
						title = phaseText
					}
					ui.Text(c, title).FontSize(13).Bold().TextColor(barTone.ink).SingleLine()
					if hasAvailable && st != nil && !st.InstallSupported && !exclusive {
						ui.Text(c, s.tr("請關閉程式後，從 Releases 手動更新。", "Close the app and update manually from Releases.")).
							FontSize(12.5).TextColor(p.body).SingleLine()
					} else if exclusive && failureText != "" {
						ui.Text(c, failureText).FontSize(12.5).TextColor(p.bad.ink).SingleLine()
					}
				})
				if hasAvailable && st != nil && !st.InstallSupported {
					if softButton(c.Key("upd-bar-rel"), p, "GitHub Releases", iconExternalLink, false).Height(30).PaddingX(12).Clicked() {
						s.openExternalURL(githubReleasesURL)
					}
				}
				if exclusive && !cancellationClosed {
					if dangerButton(c.Key("upd-bar-cancel"), p, s.tr("取消更新", "Cancel update"), iconStop, false).Height(30).PaddingX(12).Clicked() {
						s.cancelUpdate()
					}
				}
				if hasAvailable && st != nil && st.InstallSupported && !exclusive {
					if primaryButton(c.Key("upd-bar-install"), p, s.tr("下載並重啟…", "Download and restart…"), iconDownload, s.updateChecking || s.otherPagesBusy()).Height(30).PaddingX(12).Clicked() {
						s.requestInstallUpdate()
					}
				}
			})
		return
	}

	// Full Settings update details card
	surfaceCard(c.Key("settings-update-card"), p).FillWidth().Padding(14, 20, 14, 20).Gap(10).Children(func() {
		sectionHeader(c, p,
			s.tr("免安裝版更新", "Portable updates"),
			s.tr("只檢查版本資訊，下載前一律先詢問您。", "Only checks release info; downloads always ask first."),
			func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Shrink(0).Children(func() {
					ui.Text(c, fmt.Sprintf("%s %s", s.tr("目前版本", "Version"), currentVersion)).FontSize(12.5).TextColor(p.muted).NoWrap().FontFeatures("tnum")
					checkLabel := s.tr("檢查更新", "Check for updates")
					if s.updateChecking {
						checkLabel = s.tr("檢查中…", "Checking…")
					}
					if softButton(c.Key("upd-check-btn"), p, checkLabel, iconRefresh, s.updateChecking || exclusive || s.updateConfirmCandidate != "").Height(30).PaddingX(11).Clicked() {
						s.checkForUpdate(false)
					}
				})
			},
		)
		ui.Box(c).FillWidth().Height(1).Background(p.subtleLine)

		// Startup auto-check toggle
		autoCheck := s.settings.autoCheckUpdatesEnabled()
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, s.tr("啟動時自動檢查更新（不會自動下載）", "Check for updates at startup (no automatic download)")).
					FontSize(13.5).FontWeight(500).TextColor(p.ink)
				ui.Text(c, s.tr("只檢查版本資訊；下載前一律先取得您的確認。", "Only release metadata is checked. Downloads always require your confirmation.")).
					FontSize(12.5).TextColor(p.muted)
			})
			if ui.Switch(c.Key("upd-auto-check"), &autoCheck).Label(s.tr("啟動時檢查更新", "Check for updates at startup")).Changed() {
				s.settings.AutoCheckUpdates = boolPtr(autoCheck)
				s.persistSettings()
			}
		})

		// Checking / Current / Available status line
		if s.updateChecking {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c)
				ui.Text(c, s.tr("檢查中…", "Checking…")).FontSize(13).TextColor(p.body)
			})
		} else if !exclusive && st != nil && st.Phase == "current" {
			noticeBannerTone(c, p, p.good, iconCheck, s.tr("已是最新版本（沒有較新的正式版本）。", "No newer stable release."))
		}

		if hasAvailable && !s.updateChecking && !exclusive {
			noticeBannerTone(c, p, p.info, iconUpdate, fmt.Sprintf("%s: %s", s.tr("有新版本", "New version available"), st.AvailableVersion))
		}

		if exclusive && phaseText != "" {
			ui.Row(c).FillWidth().Padding(10, 14, 10, 12).Gap(10).Radius(10).AlignItems(ui.Center).Background(p.info.background).Border(1, p.info.dot.Alpha(0.24)).Children(func() {
				ui.Spinner(c)
				ui.Text(c, phaseText).FontSize(13).FontWeight(600).TextColor(p.info.ink).Grow(1)
				if !cancellationClosed {
					if dangerButton(c.Key("upd-card-cancel"), p, s.tr("取消更新", "Cancel update"), iconStop, false).Height(30).PaddingX(12).Clicked() {
						s.cancelUpdate()
					}
				}
			})
		}

		if st != nil && !st.InstallSupported {
			msg := s.tr("目前無法自動安裝更新。", "Automatic installation is currently unavailable.")
			if st.Error == "" && strings.TrimSpace(st.UnsupportedReason) != "" {
				reason := updateFailureText(s.settings.Locale, st, st.UnsupportedReason)
				msg += " " + reason
			}
			ui.Text(c, msg).FontSize(12.5).TextColor(p.muted)
		}

		if hasAvailable && st != nil && !st.InstallSupported {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, s.tr("請關閉程式後，從 Releases 手動更新。", "Close the app and update manually from Releases.")).
					FontSize(13).TextColor(p.body).Grow(1)
				if softButton(c.Key("upd-card-rel"), p, "GitHub Releases", iconExternalLink, false).Height(32).Clicked() {
					s.openExternalURL(githubReleasesURL)
				}
			})
		}

		if failureText != "" {
			noticeBannerTone(c, p, p.bad, iconAlert, failureText)
		}

		// Collapsible changelog for latest release
		if !s.updateChecking && st != nil && strings.TrimSpace(st.ChangelogVersion) != "" {
			ui.Column(c).FillWidth().Radius(10).Background(p.field).Border(1, p.line).Children(func() {
				toggleIcon := iconChevronDown
				if s.updateNotesExpanded {
					toggleIcon = iconChevronUp
				}
				hdr := pressable(ui.ButtonBase(c.Key("upd-notes-toggle")), 0.99).
					Label(s.tr("更新日誌", "Changelog")).
					FillWidth().
					Padding(10, 14, 10, 14).
					Gap(8).
					Radius(10).
					Justify(ui.SpaceBetween).
					AlignItems(ui.Center)
				hdr.Children(func() {
					ui.Text(c, fmt.Sprintf("%s — %s v%s",
						s.tr("更新日誌", "Changelog"),
						s.tr("GitHub 最新正式版本", "Latest GitHub Release"),
						strings.TrimPrefix(st.ChangelogVersion, "v"),
					)).FontSize(13).FontWeight(600).TextColor(p.ink).SingleLine().Grow(1)
					ui.Icon(c, toggleIcon).Size(15, 15).TextColor(p.muted)
				})
				if hdr.Clicked() {
					s.updateNotesExpanded = !s.updateNotesExpanded
				}
				if s.updateNotesExpanded {
					body := strings.TrimSpace(st.ChangelogBody)
					if body == "" {
						body = s.tr("此正式版本未提供更新日誌。", "This release has no changelog.")
					}
					ui.Box(c).FillWidth().Height(1).Background(p.line)
					ui.Scroll(c).FillWidth().MaxHeight(200).Padding(12, 14, 12, 14).Children(func() {
						ui.Text(c, body).FontSize(12.5).TextColor(p.body)
					})
				}
			})
		}

		if hasAvailable && st != nil && st.InstallSupported {
			ui.Row(c).FillWidth().Gap(10).Justify(ui.End).AlignItems(ui.Center).Children(func() {
				if primaryButton(c.Key("upd-install-btn"), p, s.tr("下載並重啟…", "Download and restart…"), iconDownload, exclusive || s.updateChecking || s.otherPagesBusy()).Clicked() {
					s.requestInstallUpdate()
				}
			})
		}
	})
}

func (s *State) renderUpdateConfirmDialog(c *ui.Context, p *palette) {
	if s.updateConfirmCandidate == "" {
		return
	}
	open := true
	curVer := "dev"
	availVer := ""
	notes := ""
	if s.updateStatus != nil {
		if strings.TrimSpace(s.updateStatus.CurrentVersion) != "" {
			curVer = s.updateStatus.CurrentVersion
		}
		availVer = s.updateStatus.AvailableVersion
		notes = strings.TrimSpace(s.updateStatus.ReleaseNotes)
	}
	modal := ui.Modal(c, &open, func() {
		ui.Column(c).Width(480).Gap(14).Padding(6).Children(func() {
			ui.Column(c).FillWidth().Gap(2).Children(func() {
				ui.Text(c, s.tr("確認更新並重啟", "Confirm update and restart")).FontSize(17).Bold().TextColor(p.ink)
				ui.Text(c, s.tr("下載並驗證更新後，程式將重新啟動。", "Download the verified update, then restart the app.")).FontSize(12.5).TextColor(p.muted)
			})

			// Version transition box
			ui.Row(c).FillWidth().Padding(14, 16, 14, 16).Radius(12).Background(p.field).Border(1, p.line).Center().Gap(16).Children(func() {
				ui.Text(c, curVer).FontSize(16).FontWeight(600).TextColor(p.body)
				ui.Text(c, "→").FontSize(16).Bold().TextColor(p.muted)
				ui.Text(c, availVer).FontSize(16).Bold().TextColor(p.accentInk)
			})

			if notes != "" {
				ui.Column(c).FillWidth().Radius(10).Background(p.field).Border(1, p.line).Children(func() {
					hdr := pressable(ui.ButtonBase(c.Key("upd-dlg-notes")), 0.99).
						Label(s.tr("更新日誌", "Changelog")).
						FillWidth().
						Padding(10, 14, 10, 14).
						Gap(8).
						Radius(10).
						Justify(ui.SpaceBetween).
						AlignItems(ui.Center)
					toggleIcon := iconChevronDown
					if s.updateDialogNotesExpanded {
						toggleIcon = iconChevronUp
					}
					hdr.Children(func() {
						ui.Text(c, fmt.Sprintf("%s v%s", s.tr("更新日誌", "Changelog"), strings.TrimPrefix(availVer, "v"))).
							FontSize(13).FontWeight(600).TextColor(p.ink).Grow(1)
						ui.Icon(c, toggleIcon).Size(15, 15).TextColor(p.muted)
					})
					if hdr.Clicked() {
						s.updateDialogNotesExpanded = !s.updateDialogNotesExpanded
					}
					if s.updateDialogNotesExpanded {
						ui.Box(c).FillWidth().Height(1).Background(p.line)
						ui.Scroll(c).FillWidth().MaxHeight(180).Padding(12, 14, 12, 14).Children(func() {
							ui.Text(c, notes).FontSize(12.5).TextColor(p.body)
						})
					}
				})
			}

			noticeBannerTone(c, p, p.warn, iconWarning, s.tr(
				"程式將關閉並重啟。未儲存的報表與預覽將遺失，請先完成並匯出工作。",
				"The app will close and restart. Unsaved reports and previews will be lost. Finish and export your work first.",
			))
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconShield).Size(15, 15).TextColor(p.accentInk)
				ui.Text(c, s.tr("已儲存的帳號與設定會保留。", "Accounts and settings are preserved.")).FontSize(12.5).TextColor(p.accentInk)
			})

			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Margin(4, 0, 0, 0).Children(func() {
				if softButton(c.Key("upd-dlg-cancel"), p, s.tr("暫時不要", "Not now"), nil, false).Clicked() {
					s.updateConfirmCandidate = ""
					s.syncUpdateBusy()
				}
				if primaryButton(c.Key("upd-dlg-confirm"), p, s.tr("確認下載並重啟", "Confirm download and restart"), iconDownload, s.otherPagesBusy()).Clicked() {
					s.installUpdateConfirmed()
				}
			})
		})
	})
	if modal.Dismissed() || !open {
		s.updateConfirmCandidate = ""
		s.syncUpdateBusy()
	}
}
