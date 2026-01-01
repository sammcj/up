(function() {
  'use strict';

  const STORAGE_KEY = 'up_twoup_config';

  function getConfig() {
    try {
      const stored = localStorage.getItem(STORAGE_KEY);
      if (stored) {
        const config = JSON.parse(stored);
        // Ensure required fields exist
        if (!config.nameMap) config.nameMap = {};
        if (!config.patternRules) config.patternRules = [];
        return config;
      }
    } catch (e) {
      console.error('Failed to load config:', e);
    }
    return { split1: 60, balancedSince: null, nameMap: {}, patternRules: [], selfName: '' };
  }

  function saveConfig(config) {
    try {
      localStorage.setItem(STORAGE_KEY, JSON.stringify(config));
      // Also save to cookie so server can read it without redirect
      syncConfigToCookie(config);
    } catch (e) {
      console.error('Failed to save config:', e);
    }
  }

  function syncConfigToCookie(config) {
    try {
      const cookieData = {
        nameMap: config.nameMap || {},
        patternRules: config.patternRules || [],
        selfName: config.selfName || ''
      };
      // Cookie expires in 1 year, accessible to all paths
      const expires = new Date(Date.now() + 365 * 24 * 60 * 60 * 1000).toUTCString();
      document.cookie = `twoup_config=${encodeURIComponent(JSON.stringify(cookieData))}; expires=${expires}; path=/; SameSite=Lax`;
    } catch (e) {
      console.error('Failed to sync config to cookie:', e);
    }
  }

  function updateFormHiddenFields(config) {
    const split1Field = document.getElementById('form-split1');
    const balancedField = document.getElementById('form-balanced-since');
    const nameMapField = document.getElementById('form-name-map');
    const patternRulesField = document.getElementById('form-pattern-rules');
    const selfNameField = document.getElementById('form-self-name');

    if (split1Field) split1Field.value = config.split1;
    if (balancedField) balancedField.value = config.balancedSince || '';
    if (nameMapField) nameMapField.value = JSON.stringify(config.nameMap || {});
    if (patternRulesField) patternRulesField.value = JSON.stringify(config.patternRules || []);
    if (selfNameField) selfNameField.value = config.selfName || '';
  }

  // Render the alias list (merged names and pattern rules)
  function renderAliases(config) {
    const list = document.getElementById('alias-list');
    const section = document.getElementById('name-aliases-section');
    if (!list) return;

    const aliases = config.nameMap || {};
    const rules = config.patternRules || [];
    const hasAliases = Object.keys(aliases).length > 0;
    const hasRules = rules.length > 0;

    // Show/hide section based on whether there are aliases or rules
    if (section) {
      section.style.display = (hasAliases || hasRules) ? '' : 'none';
    }

    if (!hasAliases && !hasRules) {
      list.innerHTML = '';
      return;
    }

    let html = '';

    // Name mappings
    if (hasAliases) {
      html += '<div class="alias-group"><strong>Name Mappings:</strong></div>';
      html += Object.entries(aliases).map(function([from, to]) {
        return '<div class="alias-item">' +
          '<span class="alias-from">' + escapeHtml(from) + '</span>' +
          '<span class="alias-arrow">→</span>' +
          '<span class="alias-to">' + escapeHtml(to) + '</span>' +
          '<button type="button" class="btn-remove-alias" data-from="' + escapeHtml(from) + '">×</button>' +
          '</div>';
      }).join('');
    }

    // Pattern rules
    if (hasRules) {
      html += '<div class="alias-group" style="margin-top: 0.75rem;"><strong>Pattern Rules:</strong></div>';
      html += rules.map(function(rule, idx) {
        return '<div class="alias-item">' +
          '<span class="alias-from">"' + escapeHtml(rule.pattern) + '"</span>' +
          '<span class="alias-arrow">→</span>' +
          '<span class="alias-to">' + escapeHtml(rule.contributor) + '</span>' +
          '<span class="alias-field">(' + rule.field + ')</span>' +
          '<button type="button" class="btn-remove-rule" data-idx="' + idx + '">×</button>' +
          '</div>';
      }).join('');
    }

    list.innerHTML = html;

    // Add remove handlers for aliases
    list.querySelectorAll('.btn-remove-alias').forEach(function(btn) {
      btn.addEventListener('click', function() {
        const from = this.dataset.from;
        delete config.nameMap[from];
        saveConfig(config);
        renderAliases(config);
        updateFormHiddenFields(config);
        const form = document.querySelector('.twoup-filter');
        if (form) form.submit();
      });
    });

    // Add remove handlers for rules
    list.querySelectorAll('.btn-remove-rule').forEach(function(btn) {
      btn.addEventListener('click', function() {
        const idx = parseInt(this.dataset.idx);
        config.patternRules.splice(idx, 1);
        saveConfig(config);
        renderAliases(config);
        updateFormHiddenFields(config);
        const form = document.querySelector('.twoup-filter');
        if (form) form.submit();
      });
    });
  }

  function escapeHtml(text) {
    const div = document.createElement('div');
    div.textContent = text;
    return div.innerHTML;
  }

  // Cache initial transaction data from embedded JSON
  async function cacheInitialData() {
    const dataEl = document.getElementById('twoup-data');
    if (!dataEl || !window.TwoUpCache) return;

    try {
      const transactions = JSON.parse(dataEl.textContent);
      if (transactions && transactions.length > 0) {
        await window.TwoUpCache.cacheTransactions(transactions);
        console.log('Cached', transactions.length, 'transactions');
      }
    } catch (e) {
      console.error('Failed to cache initial data:', e);
    }
  }

  // Fetch transactions, using cache for historical data
  async function fetchWithCache(accountId, since, until) {
    if (!window.TwoUpCache) {
      // Fallback: fetch everything from API
      const resp = await fetch('/api/twoup/transactions?account=' + encodeURIComponent(accountId) +
        '&since=' + encodeURIComponent(since) + '&until=' + encodeURIComponent(until));
      return resp.json();
    }

    const today = new Date().toISOString().split('T')[0];

    // Get cached transactions for this account
    const cached = await window.TwoUpCache.getCachedTransactions(accountId, since, until);
    const cachedIds = new Set(cached.map(function(t) { return t.id; }));

    // Determine what we need to fetch
    // Historical data (before today) should be in cache
    // Recent data (today) always needs fresh fetch
    let fetchSince = since;

    if (cached.length > 0) {
      // Find the latest cached transaction date
      let latestCached = cached[0].createdAt.split('T')[0];
      cached.forEach(function(t) {
        const d = t.createdAt.split('T')[0];
        if (d > latestCached) latestCached = d;
      });

      // Only fetch from day before latest cached (to catch any we missed)
      // But always re-fetch today's data
      const dayBeforeLatest = new Date(latestCached);
      dayBeforeLatest.setDate(dayBeforeLatest.getDate() - 1);
      const refetchFrom = dayBeforeLatest.toISOString().split('T')[0];

      if (refetchFrom > since) {
        fetchSince = refetchFrom;
      }
    }

    // Fetch new/recent data
    const resp = await fetch('/api/twoup/transactions?account=' + encodeURIComponent(accountId) +
      '&since=' + encodeURIComponent(fetchSince) + '&until=' + encodeURIComponent(until));
    const fresh = await resp.json();

    // Cache the fresh data
    if (fresh && fresh.length > 0) {
      await window.TwoUpCache.cacheTransactions(fresh);
    }

    // Merge: use cached for older data, fresh for recent
    const merged = [];
    const seenIds = new Set();

    // Add fresh data first (it's more up to date)
    fresh.forEach(function(t) {
      if (!seenIds.has(t.id)) {
        merged.push(t);
        seenIds.add(t.id);
      }
    });

    // Add cached data that's not in fresh
    cached.forEach(function(t) {
      if (!seenIds.has(t.id)) {
        merged.push(t);
        seenIds.add(t.id);
      }
    });

    // Filter to requested date range
    return merged.filter(function(t) {
      const d = t.createdAt.split('T')[0];
      return d >= since && d <= until;
    });
  }

  // Calculate contributions from transactions
  function calculateContributions(transactions, split1) {
    const contributions = {};
    const counts = {};

    transactions.forEach(function(tx) {
      const performer = tx.performer || 'Unknown';
      contributions[performer] = (contributions[performer] || 0) + tx.amount;
      counts[performer] = (counts[performer] || 0) + 1;
    });

    let grandTotal = 0;
    for (const name in contributions) {
      grandTotal += contributions[name];
    }

    const partners = Object.keys(contributions).sort();
    const split2 = 100 - split1;

    const summaries = partners.map(function(name, i) {
      const amount = contributions[name];
      const percentage = grandTotal > 0 ? (amount / grandTotal) * 100 : 0;
      const expectedPercent = i === 0 ? split1 : split2;
      const expectedAmount = Math.round(grandTotal * expectedPercent / 100);
      const difference = amount - expectedAmount;

      return {
        name: name,
        total: amount,
        percentage: percentage,
        expectedPercent: expectedPercent,
        expectedAmount: expectedAmount,
        difference: difference,
        transferCount: counts[name]
      };
    });

    return { summaries: summaries, grandTotal: grandTotal, partners: partners };
  }

  // Format cents as dollars
  function formatCents(cents) {
    return '$' + (cents / 100).toFixed(2);
  }

  // Format percentage
  function formatPercent(p) {
    return p.toFixed(1) + '%';
  }

  // Calculate progress width
  function progressWidth(actual, expected) {
    if (expected <= 0) return 0;
    const width = (actual / expected) * 100;
    return Math.min(width, 100);
  }

  // Render contribution cards
  function renderContributions(result) {
    const container = document.querySelector('.contribution-cards');
    const summaryContainer = document.querySelector('.contribution-summary');
    const emptyState = document.querySelector('.twoup-section:nth-child(2) .empty-state');
    const balanceActions = document.querySelector('.balance-actions');

    if (!container) return;

    if (result.summaries.length === 0) {
      container.style.display = 'none';
      if (summaryContainer) summaryContainer.style.display = 'none';
      if (balanceActions) balanceActions.style.display = 'none';
      if (emptyState) {
        emptyState.style.display = 'block';
      } else {
        // Create empty state
        const section = document.querySelector('.twoup-section:nth-child(2)');
        const empty = document.createElement('div');
        empty.className = 'empty-state';
        empty.innerHTML = '<p>No contributions found for this period.</p>';
        section.appendChild(empty);
      }
      return;
    }

    if (emptyState) emptyState.style.display = 'none';
    container.style.display = '';
    if (summaryContainer) summaryContainer.style.display = '';
    if (balanceActions) balanceActions.style.display = '';

    // Update total
    const totalAmount = document.querySelector('.total-amount');
    if (totalAmount) {
      totalAmount.textContent = formatCents(result.grandTotal);
    }

    // Update partner names in split config
    if (result.partners.length >= 1) {
      const name1 = document.getElementById('partner1-name');
      const calcName1 = document.getElementById('calc-name1');
      if (name1) name1.textContent = result.partners[0];
      if (calcName1) calcName1.textContent = result.partners[0];
    }
    if (result.partners.length >= 2) {
      const name2 = document.getElementById('partner2-name');
      const calcName2 = document.getElementById('calc-name2');
      if (name2) name2.textContent = result.partners[1];
      if (calcName2) calcName2.textContent = result.partners[1];
    }

    // Render cards
    container.innerHTML = result.summaries.map(function(contrib) {
      const diffClass = contrib.difference > 0 ? 'diff-positive' : (contrib.difference < 0 ? 'diff-negative' : '');
      let diffText = 'On target';
      if (contrib.difference > 0) {
        diffText = '+' + formatCents(contrib.difference) + ' over';
      } else if (contrib.difference < 0) {
        diffText = formatCents(contrib.difference) + ' under';
      }

      return '<div class="contribution-card">' +
        '<div class="contrib-header">' +
          '<span class="contrib-name">' + contrib.name + '</span>' +
          '<span class="contrib-count">' + contrib.transferCount + ' transfers</span>' +
        '</div>' +
        '<div class="contrib-amount">' + formatCents(contrib.total) + '</div>' +
        '<div class="contrib-progress">' +
          '<div class="progress-bar">' +
            '<div class="progress-fill" style="width: ' + progressWidth(contrib.percentage, contrib.expectedPercent) + '%"></div>' +
          '</div>' +
          '<div class="progress-labels">' +
            '<span>' + formatPercent(contrib.percentage) + ' actual</span>' +
            '<span>' + formatPercent(contrib.expectedPercent) + ' expected</span>' +
          '</div>' +
        '</div>' +
        '<div class="contrib-diff ' + diffClass + '">' + diffText + '</div>' +
      '</div>';
    }).join('');
  }

  // Handle form submission with caching
  async function handleFormSubmit(e) {
    e.preventDefault();

    const form = e.target;
    const accountId = form.querySelector('#account').value;
    const since = form.querySelector('#since').value;
    const until = form.querySelector('#until').value;
    const config = getConfig();

    // Show loading state
    const container = document.querySelector('.contribution-cards');
    if (container) {
      container.innerHTML = '<div class="loading">Loading...</div>';
    }

    try {
      // Fetch with caching
      const transactions = await fetchWithCache(accountId, since, until);

      // Apply balanced_since filter if set
      let filtered = transactions;
      if (config.balancedSince) {
        filtered = transactions.filter(function(t) {
          return t.createdAt.split('T')[0] >= config.balancedSince;
        });
      }

      // Calculate and render
      const result = calculateContributions(filtered, config.split1);
      renderContributions(result);

      // Update URL without reloading
      const url = new URL(window.location);
      url.searchParams.set('account', accountId);
      url.searchParams.set('since', since);
      url.searchParams.set('until', until);
      url.searchParams.set('split1', config.split1);
      if (config.balancedSince) {
        url.searchParams.set('balanced_since', config.balancedSince);
      }
      window.history.replaceState({}, '', url);

    } catch (err) {
      console.error('Failed to fetch transactions:', err);
      // Fallback: submit form normally
      form.submit();
    }
  }

  function init() {
    const config = getConfig();

    // Ensure cookie is in sync with localStorage for server-side access
    syncConfigToCookie(config);

    // Check if localStorage has mappings that need to be applied
    // If so, redirect to apply them on initial page load
    const urlParams = new URLSearchParams(window.location.search);
    const urlNameMap = urlParams.get('name_map') || '{}';
    const urlPatternRules = urlParams.get('pattern_rules') || '[]';
    const urlSelfName = urlParams.get('self_name') || '';
    const localNameMap = JSON.stringify(config.nameMap || {});
    const localPatternRules = JSON.stringify(config.patternRules || []);
    const localSelfName = config.selfName || '';

    // Check if we have config in URL that should be synced to localStorage
    const hasUrlConfig = urlNameMap !== '{}' || urlPatternRules !== '[]' || urlSelfName !== '';
    const hasLocalConfig = Object.keys(config.nameMap || {}).length > 0 ||
                           (config.patternRules || []).length > 0 ||
                           localSelfName !== '';
    const configDiffers = urlNameMap !== localNameMap || urlPatternRules !== localPatternRules || urlSelfName !== localSelfName;
    const alreadyApplied = urlParams.has('_applied');

    // Sync URL config to localStorage if URL has config we don't have locally
    if (hasUrlConfig && configDiffers) {
      try {
        const urlNameMapObj = JSON.parse(urlNameMap);
        const urlPatternRulesArr = JSON.parse(urlPatternRules);
        // Merge URL config into local config (URL takes precedence for new items)
        for (const [key, val] of Object.entries(urlNameMapObj)) {
          if (!config.nameMap[key]) {
            config.nameMap[key] = val;
          }
        }
        for (const rule of urlPatternRulesArr) {
          const exists = config.patternRules.some(r =>
            r.pattern === rule.pattern && r.field === rule.field && r.contributor === rule.contributor
          );
          if (!exists) {
            config.patternRules.push(rule);
          }
        }
        if (urlSelfName && !config.selfName) {
          config.selfName = urlSelfName;
        }
        saveConfig(config);
      } catch (e) {
        console.error('Failed to sync URL config to localStorage:', e);
      }
    }

    // Re-compute after potential merge
    const mergedNameMap = JSON.stringify(config.nameMap || {});
    const mergedPatternRules = JSON.stringify(config.patternRules || []);
    const mergedSelfName = config.selfName || '';
    const mergedHasConfig = Object.keys(config.nameMap || {}).length > 0 ||
                            (config.patternRules || []).length > 0 ||
                            mergedSelfName !== '';
    const stillDiffers = urlNameMap !== mergedNameMap || urlPatternRules !== mergedPatternRules || urlSelfName !== mergedSelfName;

    // Only redirect if we have local config AND it differs from URL
    // AND we haven't already tried (check for a marker param)
    if (mergedHasConfig && stillDiffers && !alreadyApplied) {
      // Redirect with localStorage config applied
      const newUrl = new URL(window.location);
      newUrl.searchParams.set('name_map', mergedNameMap);
      newUrl.searchParams.set('pattern_rules', mergedPatternRules);
      newUrl.searchParams.set('split1', config.split1 || 60);
      if (mergedSelfName) {
        newUrl.searchParams.set('self_name', mergedSelfName);
      }
      if (config.balancedSince) {
        newUrl.searchParams.set('balanced_since', config.balancedSince);
      }
      newUrl.searchParams.set('_applied', '1');
      window.location.replace(newUrl.toString());
      return; // Stop init, page will reload
    }

    // Remove the marker param from URL display (cosmetic)
    if (alreadyApplied) {
      const cleanUrl = new URL(window.location);
      cleanUrl.searchParams.delete('_applied');
      window.history.replaceState({}, '', cleanUrl.toString());
    }

    // Cache initial data
    cacheInitialData();

    // Render merged names list
    renderAliases(config);

    // Contributor card selection for merging/renaming
    const selectedContributors = [];
    const mergeBtn = document.getElementById('merge-selected');
    const renameBtn = document.getElementById('rename-selected');
    const classifyBtn = document.getElementById('classify-unknown');
    const selectionHint = document.getElementById('selection-hint');

    function updateSelectionButtons() {
      const count = selectedContributors.length;
      const hasUnknown = selectedContributors.includes('Unknown');

      // Rename button: show when exactly 1 selected (but not Unknown)
      if (renameBtn) {
        renameBtn.style.display = (count === 1 && !hasUnknown) ? '' : 'none';
      }

      // Classify button: show when Unknown is the only one selected
      if (classifyBtn) {
        classifyBtn.style.display = (count === 1 && hasUnknown) ? '' : 'none';
      }

      // Merge button: show when 2+ selected
      if (mergeBtn) {
        mergeBtn.style.display = count >= 2 ? '' : 'none';
        if (count >= 2) {
          mergeBtn.textContent = 'Merge ' + count + ' Selected';
        }
      }

      // Update hint text
      if (selectionHint) {
        if (count === 0) {
          selectionHint.textContent = 'Click contributors to select, then merge or rename';
        } else if (count === 1 && hasUnknown) {
          selectionHint.textContent = 'Create rules to classify Unknown transactions';
        } else if (count === 1) {
          selectionHint.textContent = 'Select another to merge, or rename this one';
        } else {
          selectionHint.textContent = 'First selected will be the merged name';
        }
      }
    }

    document.querySelectorAll('.contribution-card').forEach(function(card) {
      card.style.cursor = 'pointer';
      card.addEventListener('click', function(e) {
        // Don't select if clicking a link (monthly breakdown)
        if (e.target.tagName === 'A' || e.target.closest('a')) return;

        const name = this.dataset.contributor;
        const idx = selectedContributors.indexOf(name);
        if (idx >= 0) {
          // Deselect
          selectedContributors.splice(idx, 1);
          this.classList.remove('selected');
        } else {
          // Select
          selectedContributors.push(name);
          this.classList.add('selected');
        }
        updateSelectionButtons();
      });
    });

    // Rename button handler
    if (renameBtn) {
      renameBtn.addEventListener('click', function() {
        if (selectedContributors.length !== 1) return;

        const oldName = selectedContributors[0];
        const newName = prompt('Rename "' + oldName + '" to:', oldName);

        if (newName && newName.trim() && newName.trim() !== oldName) {
          // Map old name to new name
          config.nameMap[oldName] = newName.trim();
          saveConfig(config);
          renderAliases(config);
          updateFormHiddenFields(config);

          // Submit the form to refresh
          const form = document.querySelector('.twoup-filter');
          if (form) form.submit();
        }
      });
    }

    // Merge button handler
    if (mergeBtn) {
      mergeBtn.addEventListener('click', function() {
        if (selectedContributors.length < 2) return;

        // First selected becomes the target name
        let targetName = selectedContributors[0];

        // Follow the chain if target is itself mapped
        while (config.nameMap[targetName]) {
          targetName = config.nameMap[targetName];
        }

        // Remove any existing mappings where the source is about to become a target
        // (prevents circular mappings)
        delete config.nameMap[targetName];

        // Map all selected to the target (including the first if it was mapped)
        for (let i = 0; i < selectedContributors.length; i++) {
          const source = selectedContributors[i];
          if (source !== targetName) {
            config.nameMap[source] = targetName;
          }
        }

        saveConfig(config);
        renderAliases(config);
        updateFormHiddenFields(config);

        // Submit the form to refresh with new mappings
        const form = document.querySelector('.twoup-filter');
        if (form) form.submit();
      });
    }

    // Classify Unknown modal
    const classifyModal = document.getElementById('classify-modal');
    const classifyModalClose = document.getElementById('classify-modal-close');
    const classifyCancel = document.getElementById('classify-cancel');
    const classifySave = document.getElementById('classify-save');
    const classifyPattern = document.getElementById('classify-pattern');
    const classifyField = document.getElementById('classify-field');
    const classifyContributor = document.getElementById('classify-contributor');
    const unknownTxList = document.getElementById('unknown-tx-list');

    function closeClassifyModal() {
      if (classifyModal) classifyModal.style.display = 'none';
    }

    // Get all known contributor names for autocomplete
    function getKnownContributors() {
      var contributors = [];
      document.querySelectorAll('.contribution-card').forEach(function(card) {
        var name = card.dataset.contributor;
        if (name && name !== 'Unknown') {
          contributors.push(name);
        }
      });
      return contributors;
    }

    function openClassifyModal() {
      if (!classifyModal) return;

      // Get Unknown transactions from embedded data
      const dataEl = document.getElementById('twoup-data');
      let transactions = [];

      if (dataEl) {
        try {
          const jsonText = dataEl.textContent.trim();
          if (jsonText) {
            transactions = JSON.parse(jsonText);
          }
        } catch (e) {
          console.error('Failed to parse transaction data:', e);
        }
      }

      const unknownTx = transactions.filter(function(tx) {
        return tx.performer === 'Unknown';
      }).slice(0, 15); // Show up to 15

      let html = '<p class="section-info">Click a transaction to use its description as pattern:</p>';
      if (unknownTx.length === 0) {
        html += '<p class="section-info" style="color: var(--text-muted);">No Unknown transactions in current data. Try adjusting the date range.</p>';
      } else {
        unknownTx.forEach(function(tx) {
          const date = new Date(tx.createdAt).toLocaleDateString();
          const amount = '$' + (tx.amount / 100).toFixed(2);
          const desc = tx.description || 'No description';
          html += '<div class="unknown-tx-item" data-desc="' + escapeHtml(desc) + '">' +
            '<div class="tx-desc">' + escapeHtml(desc) + '</div>' +
            '<div class="tx-meta">' + amount + ' · ' + date + '</div>' +
            '</div>';
        });
      }

      unknownTxList.innerHTML = html;

      // Add click handlers to transaction items
      unknownTxList.querySelectorAll('.unknown-tx-item').forEach(function(item) {
        item.addEventListener('click', function() {
          const desc = this.dataset.desc;
          if (classifyPattern) classifyPattern.value = desc;
        });
      });

      // Populate contributor datalist for autocomplete
      const datalist = document.getElementById('contributor-suggestions');
      if (datalist) {
        const contributors = getKnownContributors();
        datalist.innerHTML = contributors.map(function(name) {
          return '<option value="' + escapeHtml(name) + '">';
        }).join('');
      }

      // Clear form
      if (classifyPattern) classifyPattern.value = '';
      if (classifyContributor) classifyContributor.value = '';
      if (classifyField) classifyField.value = 'description';

      classifyModal.style.display = 'flex';
    }

    if (classifyBtn) {
      classifyBtn.addEventListener('click', openClassifyModal);
    }

    if (classifyModalClose) {
      classifyModalClose.addEventListener('click', closeClassifyModal);
    }

    if (classifyCancel) {
      classifyCancel.addEventListener('click', closeClassifyModal);
    }

    if (classifyModal) {
      classifyModal.addEventListener('click', function(e) {
        if (e.target === classifyModal) closeClassifyModal();
      });
    }

    if (classifySave) {
      classifySave.addEventListener('click', function() {
        const pattern = classifyPattern ? classifyPattern.value.trim() : '';
        const field = classifyField ? classifyField.value : 'description';
        const contributor = classifyContributor ? classifyContributor.value.trim() : '';

        if (!pattern || !contributor) {
          alert('Please enter both a pattern and contributor name.');
          return;
        }

        // Add the pattern rule
        config.patternRules.push({
          pattern: pattern,
          field: field,
          contributor: contributor
        });

        saveConfig(config);
        updateFormHiddenFields(config);
        closeClassifyModal();

        // Submit form to refresh
        const form = document.querySelector('.twoup-filter');
        if (form) form.submit();
      });
    }

    // Update split inputs from localStorage if not set from URL
    if (!urlParams.has('split1')) {
      const split1Input = document.getElementById('split1');
      const split2Input = document.getElementById('split2');
      if (split1Input && split2Input) {
        split1Input.value = config.split1;
        split2Input.value = 100 - config.split1;
      }
    }

    // Update hidden fields
    updateFormHiddenFields(config);

    // Split input sync and auto-save
    const split1Input = document.getElementById('split1');
    const split2Input = document.getElementById('split2');
    if (split1Input && split2Input) {
      split1Input.addEventListener('input', function() {
        let val = parseInt(this.value) || 0;
        if (val < 0) val = 0;
        if (val > 100) val = 100;
        split2Input.value = 100 - val;

        config.split1 = val;
        saveConfig(config);
        updateFormHiddenFields(config);

        // Recalculate contributions with new split
        recalculateWithCurrentData(config.split1);
      });
    }

    // Self name input - save and refresh on change
    const selfNameInput = document.getElementById('self-name');
    if (selfNameInput) {
      // If server auto-detected selfName, save it to localStorage
      if (selfNameInput.value && !config.selfName) {
        config.selfName = selfNameInput.value;
        saveConfig(config);
      }
      // Set initial value from config if not already set by server
      if (!selfNameInput.value && config.selfName) {
        selfNameInput.value = config.selfName;
      }
      selfNameInput.addEventListener('change', function() {
        config.selfName = this.value.trim();
        saveConfig(config);
        updateFormHiddenFields(config);
        // Refresh to apply the new selfName
        const form = document.querySelector('.twoup-filter');
        if (form) form.submit();
      });
    }

    // Let form submit normally to server - server-side processing applies all config correctly
    // Client-side caching disabled for now as it doesn't pass pattern rules/name maps/selfName

    // Mark as even button
    const markEvenBtn = document.getElementById('mark-even');
    if (markEvenBtn) {
      markEvenBtn.addEventListener('click', function() {
        if (confirm('Mark contributions as even from today? This will reset balance tracking.')) {
          const today = new Date().toISOString().split('T')[0];
          config.balancedSince = today;
          saveConfig(config);

          const url = new URL(window.location);
          url.searchParams.set('balanced_since', today);
          url.searchParams.set('split1', config.split1);
          window.location = url;
        }
      });
    }

    // Clear balanced button
    const clearBalancedBtn = document.getElementById('clear-balanced');
    if (clearBalancedBtn) {
      clearBalancedBtn.addEventListener('click', function() {
        config.balancedSince = null;
        saveConfig(config);

        const url = new URL(window.location);
        url.searchParams.delete('balanced_since');
        window.location = url;
      });
    }

    // Calculator - instant client-side calculation
    const calcAmountInput = document.getElementById('calc_amount');
    const calcAmount1 = document.getElementById('calc-amount1');
    const calcAmount2 = document.getElementById('calc-amount2');
    const calcPercent1 = document.getElementById('calc-percent1');
    const calcPercent2 = document.getElementById('calc-percent2');

    function updateCalculator() {
      const amount = parseFloat(calcAmountInput.value) || 0;
      const split1 = config.split1;
      const split2 = 100 - split1;

      const amount1 = (amount * split1 / 100).toFixed(2);
      const amount2 = (amount * split2 / 100).toFixed(2);

      if (calcAmount1) calcAmount1.textContent = '$' + amount1;
      if (calcAmount2) calcAmount2.textContent = '$' + amount2;
      if (calcPercent1) calcPercent1.textContent = split1;
      if (calcPercent2) calcPercent2.textContent = split2;
    }

    if (calcAmountInput) {
      calcAmountInput.addEventListener('input', updateCalculator);
      if (split1Input) {
        split1Input.addEventListener('input', updateCalculator);
      }
      updateCalculator();
    }

    // Copy buttons
    document.querySelectorAll('.btn-copy').forEach(function(btn) {
      btn.addEventListener('click', function() {
        var amount = this.dataset.amount;
        if (!amount && this.dataset.target) {
          var targetEl = document.getElementById(this.dataset.target);
          if (targetEl) {
            amount = targetEl.textContent.replace('$', '');
          }
        }
        if (amount) {
          navigator.clipboard.writeText(amount).then(function() {
            btn.textContent = 'Copied!';
            setTimeout(function() {
              btn.textContent = 'Copy';
            }, 1500);
          }).catch(function(err) {
            console.error('Copy failed:', err);
          });
        }
      });
    });
  }

  // Recalculate with current cached data when split changes
  async function recalculateWithCurrentData(split1) {
    if (!window.TWOUP_CONFIG || !window.TWOUP_CONFIG.accountId) return;

    const cfg = window.TWOUP_CONFIG;
    const config = getConfig();

    try {
      const transactions = await window.TwoUpCache.getCachedTransactions(
        cfg.accountId, cfg.since, cfg.until
      );

      let filtered = transactions;
      if (cfg.balancedSince) {
        filtered = transactions.filter(function(t) {
          return t.createdAt.split('T')[0] >= cfg.balancedSince;
        });
      }

      const result = calculateContributions(filtered, split1);
      renderContributions(result);
    } catch (err) {
      console.error('Failed to recalculate:', err);
    }
  }

  // Run on DOM ready
  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
