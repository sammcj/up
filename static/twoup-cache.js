(function() {
  'use strict';

  const DB_NAME = 'up_twoup_cache';
  const DB_VERSION = 1;
  const STORE_NAME = 'transactions';

  let db = null;

  // Open IndexedDB
  function openDB() {
    return new Promise(function(resolve, reject) {
      if (db) {
        resolve(db);
        return;
      }

      const request = indexedDB.open(DB_NAME, DB_VERSION);

      request.onerror = function() {
        reject(request.error);
      };

      request.onsuccess = function() {
        db = request.result;
        resolve(db);
      };

      request.onupgradeneeded = function(event) {
        const database = event.target.result;
        if (!database.objectStoreNames.contains(STORE_NAME)) {
          const store = database.createObjectStore(STORE_NAME, { keyPath: 'id' });
          store.createIndex('accountId', 'accountId', { unique: false });
          store.createIndex('accountDate', ['accountId', 'createdAt'], { unique: false });
        }
      };
    });
  }

  // Get cached transactions for account within date range
  async function getCachedTransactions(accountId, since, until) {
    const database = await openDB();
    return new Promise(function(resolve, reject) {
      const tx = database.transaction(STORE_NAME, 'readonly');
      const store = tx.objectStore(STORE_NAME);
      const index = store.index('accountId');
      const request = index.getAll(accountId);

      request.onsuccess = function() {
        const all = request.result || [];
        // Filter to date range
        const filtered = all.filter(function(t) {
          return t.createdAt >= since && t.createdAt <= until;
        });
        resolve(filtered);
      };

      request.onerror = function() {
        reject(request.error);
      };
    });
  }

  // Store transactions in cache
  async function cacheTransactions(transactions) {
    if (!transactions || transactions.length === 0) return;

    const database = await openDB();
    return new Promise(function(resolve, reject) {
      const tx = database.transaction(STORE_NAME, 'readwrite');
      const store = tx.objectStore(STORE_NAME);

      transactions.forEach(function(t) {
        store.put(t);
      });

      tx.oncomplete = function() {
        resolve();
      };

      tx.onerror = function() {
        reject(tx.error);
      };
    });
  }

  // Get the latest transaction date we have cached for an account
  async function getLatestCachedDate(accountId) {
    const database = await openDB();
    return new Promise(function(resolve, reject) {
      const tx = database.transaction(STORE_NAME, 'readonly');
      const store = tx.objectStore(STORE_NAME);
      const index = store.index('accountId');
      const request = index.getAll(accountId);

      request.onsuccess = function() {
        const all = request.result || [];
        if (all.length === 0) {
          resolve(null);
          return;
        }
        // Find the latest createdAt
        let latest = all[0].createdAt;
        all.forEach(function(t) {
          if (t.createdAt > latest) {
            latest = t.createdAt;
          }
        });
        resolve(latest);
      };

      request.onerror = function() {
        reject(request.error);
      };
    });
  }

  // Expose to global scope
  window.TwoUpCache = {
    openDB: openDB,
    getCachedTransactions: getCachedTransactions,
    cacheTransactions: cacheTransactions,
    getLatestCachedDate: getLatestCachedDate
  };
})();
