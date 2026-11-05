(() => {
        try {
          const saved = JSON.parse(localStorage.getItem('rta-sales-desktop-settings-v2') || localStorage.getItem('rta-sales-desktop-settings-v1') || '{}');
          const preference = saved.theme === 'light' || saved.theme === 'dark' ? saved.theme : 'system';
          const theme = preference === 'system'
            ? (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light')
            : preference;
          document.documentElement.dataset.theme = theme;
          document.documentElement.style.colorScheme = theme;
          document.querySelector('meta[name="theme-color"]')?.setAttribute('content', theme === 'dark' ? '#0f1217' : '#f4f6f8');
        } catch {
          document.documentElement.dataset.theme = 'light';
        }
      })();
