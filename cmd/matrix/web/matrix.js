(function () {
    'use strict';

    // ===== Config =====
    var PAGE_SIZE = 50;
    var DEBOUNCE_MS = 300;
    // ===== State =====
    var state = {
        songs: { items: [], total: 0, query: '', offset: 0, expandedId: null },
        users: { items: [], total: 0, query: '', offset: 0, expandedId: null }
    };

    // ===== DOM Refs =====
    var $ = function (id) { return document.getElementById(id); };
    var songSearch = $('song-search');
    var songList = $('song-list');
    var songPagination = $('song-pagination');
    var songCount = $('song-count');
    var userSearch = $('user-search');
    var userList = $('user-list');
    var userPagination = $('user-pagination');
    var userCount = $('user-count');

    // ===== Helpers =====
    function esc(s) {
        if (!s) return '';
        var d = document.createElement('div');
        d.appendChild(document.createTextNode(s));
        return d.innerHTML;
    }

    function toast(msg, type) {
        type = type || 'success';
        var el = document.createElement('div');
        el.className = 'toast toast-' + type;
        el.textContent = msg;
        $('toast-container').appendChild(el);
        setTimeout(function () {
            el.classList.add('toast-out');
            setTimeout(function () { el.remove(); }, 250);
        }, 3000);
    }

    function api(method, url, body) {
        var opts = { method: method, headers: {} };
        if (body instanceof FormData) {
            opts.body = body;
        } else if (body) {
            opts.headers['Content-Type'] = 'application/json';
            opts.body = JSON.stringify(body);
        }
        return fetch(url, opts).then(function (r) {
            if (!r.ok) {
                return r.text().then(function (t) {
                    throw new Error(t || 'Request failed (' + r.status + ')');
                });
            }
            var ct = r.headers.get('content-type') || '';
            if (ct.indexOf('json') !== -1) return r.json();
            return r.text();
        });
    }

    function debounce(fn, ms) {
        var t;
        return function () {
            var self = this, args = arguments;
            clearTimeout(t);
            t = setTimeout(function () { fn.apply(self, args); }, ms);
        };
    }

    // ===== Tabs =====
    var tabBtns = document.querySelectorAll('.tab-btn');
    var panels = document.querySelectorAll('.tab-panel');

    function switchTab(name) {
        tabBtns.forEach(function (b) { b.classList.toggle('active', b.dataset.tab === name); });
        panels.forEach(function (p) { p.classList.toggle('active', p.id === 'panel-' + name); });
        if (name === 'settings') loadStats();
        if (name === 'songs' && state.songs.items.length === 0) loadSongs();
        if (name === 'users' && state.users.items.length === 0) loadUsers();
    }

    tabBtns.forEach(function (b) {
        b.addEventListener('click', function () { switchTab(b.dataset.tab); });
    });

    // ===== Songs =====
    function loadSongs() {
        var params = new URLSearchParams();
        if (state.songs.query) params.set('q', state.songs.query);
        params.set('limit', PAGE_SIZE);
        params.set('offset', state.songs.offset);
        songList.innerHTML = '<div class="loading">Loading songs...</div>';
        api('GET', '/api/songs?' + params.toString()).then(function (data) {
            state.songs.items = data.songs || [];
            state.songs.total = data.total || 0;
            renderSongs();
            renderSongPagination();
            songCount.textContent = state.songs.total + ' song' + (state.songs.total !== 1 ? 's' : '') + ' found';
        }).catch(function (err) {
            songList.innerHTML = '<div class="empty-state">Error loading songs: ' + esc(err.message) + '</div>';
            songCount.textContent = '';
        });
    }

    function renderSongs() {
        if (!state.songs.items.length) {
            songList.innerHTML = '<div class="empty-state">No songs found.</div>';
            return;
        }
        var html = '';
        state.songs.items.forEach(function (s) {
            var isExpanded = state.songs.expandedId === s.songNo;
            html += '<div class="song-row' + (isExpanded ? ' expanded' : '') + '" data-id="' + s.songNo + '">';
            html += '<span class="song-number">' + esc(String(s.songNo)) + '</span>';
            html += '<div class="song-info"><div class="song-title">' + esc(s.title) + '</div>';
            html += '<div class="song-artist">' + esc(s.artist) + '</div></div>';
            var typeLabels = {'0012':'CDG','0002':'MTV','0001':'MIDI','0003':'Chorus'};
            html += '<div class="song-badges">';
            if (s.songType && typeLabels[s.songType]) html += '<span class="badge badge-type">' + typeLabels[s.songType] + '</span>';
            if (s.genre) html += '<span class="badge badge-genre">' + esc(s.genre) + '</span>';
            if (s.language) html += '<span class="badge badge-lang">' + esc(LANG_MAP[s.language] || s.language) + '</span>';
            html += '</div>';
            html += '<button class="song-delete" data-del="' + s.songNo + '" title="Delete">&times;</button>';
            html += '</div>';
            if (isExpanded) {
                html += '<div class="inline-editor" id="editor-' + s.songNo + '"><div class="loading">Loading details...</div></div>';
            }
        });
        songList.innerHTML = html;
        if (state.songs.expandedId !== null) {
            loadSongDetails(state.songs.expandedId);
        }
    }

    function loadSongDetails(id) {
        api('GET', '/api/songs?id=' + id).then(function (song) {
            var el = $('editor-' + id);
            if (!el) return;
            renderEditor(el, song);
        }).catch(function (err) {
            var el = $('editor-' + id);
            if (el) el.innerHTML = '<div class="empty-state">Error: ' + esc(err.message) + '</div>';
        });
    }

    var GENRES = [];
    var LANGS = [];
    var LANG_MAP = {};
    var SONG_TYPES = {'0012':'CDG','0002':'MTV','0001':'MIDI','0003':'Chorus'};
    var EDITOR_FIELDS = ['title', 'artist', 'songType', 'genre', 'language', 'useYN'];
    var EDITOR_LABELS = { title: 'Title', artist: 'Artist', songType: 'Song Type', genre: 'Genre', language: 'Language', useYN: 'Enabled' };

    // Load genres and languages from external config
    (function loadConfig() {
        var xhr = new XMLHttpRequest();
        xhr.open('GET', '/config.json', false); // synchronous — runs before UI
        xhr.send();
        if (xhr.status === 200) {
            var cfg = JSON.parse(xhr.responseText);
            GENRES = cfg.genres || GENRES;
            LANGS = cfg.languages || LANGS;
            LANG_MAP = {};
            LANGS.forEach(function (l) { LANG_MAP[l.code] = l.name; });
        }
    })();

    function renderEditor(el, song) {
        var html = '<div class="editor-fields">';
        EDITOR_FIELDS.forEach(function (k) {
            var val = song[k] != null ? String(song[k]) : '';
            var label = EDITOR_LABELS[k] || k;
            html += '<div class="editor-field"><label>' + esc(label) + '</label>';
            if (k === 'songType') {
                html += '<select data-key="' + esc(k) + '">';
                Object.keys(SONG_TYPES).forEach(function (code) {
                    html += '<option value="' + code + '"' + (val === code ? ' selected' : '') + '>' + SONG_TYPES[code] + '</option>';
                });
                html += '</select>';
            } else if (k === 'genre') {
                html += '<select data-key="' + esc(k) + '">';
                html += '<option value="">--</option>';
                GENRES.forEach(function (g) {
                    html += '<option' + (val === g ? ' selected' : '') + '>' + esc(g) + '</option>';
                });
                html += '</select>';
            } else if (k === 'language') {
                html += '<select data-key="' + esc(k) + '">';
                LANGS.forEach(function (l) {
                    html += '<option value="' + l.code + '"' + (val === l.code ? ' selected' : '') + '>' + esc(l.name) + '</option>';
                });
                html += '</select>';
            } else {
                html += '<input type="text" data-key="' + esc(k) + '" value="' + esc(val).replace(/"/g, '&quot;') + '">';
            }
            html += '</div>';
        });
        html += '</div>';
        html += '<div class="editor-actions">';
        html += '<button class="btn btn-small" data-action="cancel-edit">Cancel</button>';
        html += '<button class="btn btn-primary btn-small" data-action="save-edit" data-id="' + song.songNo + '">Save</button>';
        html += '</div>';
        el.innerHTML = html;
    }

    songList.addEventListener('click', function (e) {
        // Delete button
        var delBtn = e.target.closest('[data-del]');
        if (delBtn) {
            e.stopPropagation();
            var id = Number(delBtn.dataset.del);
            showConfirm('Delete song #' + id + '? This cannot be undone.', function () {
                api('DELETE', '/api/songs?id=' + id).then(function () {
                    toast('Song deleted');
                    loadSongs();
                }).catch(function (err) { toast(err.message, 'error'); });
            });
            return;
        }

        // Cancel edit
        if (e.target.dataset.action === 'cancel-edit') {
            state.songs.expandedId = null;
            renderSongs();
            return;
        }

        // Save edit
        if (e.target.dataset.action === 'save-edit') {
            var songNo = Number(e.target.dataset.id);
            var editor = $('editor-' + songNo);
            var body = { songNo: songNo };
            editor.querySelectorAll('[data-key]').forEach(function (inp) {
                body[inp.dataset.key] = inp.value;
            });
            api('PUT', '/api/songs', body).then(function () {
                toast('Song updated');
                state.songs.expandedId = null;
                loadSongs();
            }).catch(function (err) { toast(err.message, 'error'); });
            return;
        }

        // Row click → expand
        var row = e.target.closest('.song-row');
        if (!row) return;
        var rid = Number(row.dataset.id);
        state.songs.expandedId = state.songs.expandedId === rid ? null : rid;
        renderSongs();
    });

    function renderSongPagination() {
        renderPagination(songPagination, state.songs.total, state.songs.offset, function (off) {
            state.songs.offset = off;
            state.songs.expandedId = null;
            loadSongs();
        });
    }

    songSearch.addEventListener('input', debounce(function () {
        state.songs.query = songSearch.value.trim();
        state.songs.offset = 0;
        state.songs.expandedId = null;
        loadSongs();
    }, DEBOUNCE_MS));

    // ===== Add Song =====
    $('btn-add-song').addEventListener('click', function () {
        var form = $('song-upload-form');
        form.style.display = form.style.display === 'none' ? '' : 'none';
        $('bulk-import-form').style.display = 'none';
    });

    // Auto-populate title and artist from MP3 filename
    function parseFilename(filename) {
        // Strip extension
        var name = filename.replace(/\.[^.]+$/, '');
        // Try "Title - Artist" or "Title-Artist" patterns
        var separators = [' - ', ' – ', '-'];
        for (var i = 0; i < separators.length; i++) {
            var idx = name.indexOf(separators[i]);
            if (idx > 0) {
                return {
                    title: name.substring(0, idx).trim(),
                    artist: name.substring(idx + separators[i].length).trim()
                };
            }
        }
        // No separator found — use entire name as title
        return { title: name.trim(), artist: '' };
    }

    function autoFillFromFile(file) {
        if (!file) return;
        var parsed = parseFilename(file.name);
        var titleEl = $('song-add-title');
        var artistEl = $('song-add-artist');
        if (!titleEl.value.trim()) titleEl.value = parsed.title;
        if (!artistEl.value.trim()) artistEl.value = parsed.artist;
    }

    $('song-mp3').addEventListener('change', function () { autoFillFromFile(this.files[0]); });
    $('song-cdg').addEventListener('change', function () { autoFillFromFile(this.files[0]); });

    // ===== Bulk Import =====
    $('btn-bulk-import').addEventListener('click', function () {
        var form = $('bulk-import-form');
        form.style.display = form.style.display === 'none' ? '' : 'none';
        $('song-upload-form').style.display = 'none';
    });
    $('btn-bulk-cancel').addEventListener('click', function () {
        $('bulk-import-form').style.display = 'none';
        $('bulk-preview').style.display = 'none';
        $('bulk-progress').style.display = 'none';
        $('btn-bulk-start').disabled = true;
    });
    var BULK_GENRES = [''].concat(GENRES);
    var BULK_LANGS = LANGS.map(function (l) { return [l.code, l.name]; });
    var BULK_TYPES = [['0012','CDG'],['0002','MTV'],['0001','MIDI'],['0003','Chorus']];

    function bulkGenreSelect(idx) {
        var html = '<select data-bulk-genre="' + idx + '" class="bulk-select">';
        BULK_GENRES.forEach(function(g) { html += '<option value="' + esc(g) + '">' + (g || '--') + '</option>'; });
        return html + '</select>';
    }
    function bulkLangSelect(idx) {
        var html = '<select data-bulk-lang="' + idx + '" class="bulk-select">';
        BULK_LANGS.forEach(function(l) { html += '<option value="' + l[0] + '"' + (l[0]==='0012' ? ' selected' : '') + '>' + l[1] + '</option>'; });
        return html + '</select>';
    }
    function bulkTypeSelect(idx) {
        var html = '<select data-bulk-type="' + idx + '" class="bulk-select">';
        BULK_TYPES.forEach(function(t) { html += '<option value="' + t[0] + '">' + t[1] + '</option>'; });
        return html + '</select>';
    }

    var bulkScanResults = [];

    function updateBulkButton() {
        var checked = document.querySelectorAll('.bulk-check[data-bulk-idx]:checked').length;
        var btn = $('btn-bulk-start');
        btn.disabled = checked === 0;
        btn.textContent = checked > 0 ? 'Import ' + checked + ' song' + (checked !== 1 ? 's' : '') : 'Import';
    }

    $('btn-bulk-scan').addEventListener('click', function () {
        var path = $('bulk-path').value.trim();
        if (!path) { toast('Enter a folder path', 'error'); return; }
        var btn = this;
        btn.disabled = true;
        btn.textContent = 'Scanning...';
        api('GET', '/api/import/scan?path=' + encodeURIComponent(path)).then(function (data) {
            bulkScanResults = data.songs || [];
            $('bulk-count').textContent = bulkScanResults.length + ' song' + (bulkScanResults.length !== 1 ? 's' : '') + ' found';
            var html = '';
            // Column headers
            html += '<div class="song-row bulk-row bulk-header">';
            html += '<input type="checkbox" class="bulk-check" id="bulk-select-all" checked>';
            html += '<div class="song-info"><strong>Song</strong></div>';
            html += '<div class="song-badges"><strong>Format</strong></div>';
            html += '<div class="bulk-selects">';
            html += '<span class="bulk-col-head">Type</span>';
            html += '<span class="bulk-col-head">Genre</span>';
            html += '<span class="bulk-col-head">Language</span>';
            html += '</div>';
            html += '</div>';

            bulkScanResults.forEach(function (s, idx) {
                var isDup = s.duplicate;
                html += '<div class="song-row bulk-row">';
                html += '<input type="checkbox" class="bulk-check" data-bulk-idx="' + idx + '"' + (isDup ? '' : ' checked') + '>';
                html += '<div class="song-info"><div class="song-title">' + esc(s.title || s.name) + '</div>';
                html += '<div class="song-artist">' + esc(s.artist) + '</div></div>';
                html += '<div class="song-badges">';
                html += s.hasCdg ? '<span class="badge badge-type">CDG</span>' : '';
                html += s.hasMp3 ? '<span class="badge badge-lang">MP3</span>' : '';
                if (isDup) html += '<span class="badge badge-dup">Possible duplicate (#' + s.dupSongNo + ')</span>';
                html += '</div>';
                html += '<div class="bulk-selects">';
                html += bulkTypeSelect(idx);
                html += bulkGenreSelect(idx);
                html += bulkLangSelect(idx);
                html += '</div>';
                html += '</div>';
            });
            $('bulk-list').innerHTML = html || '<div class="empty-state">No MP3 files found</div>';
            $('bulk-preview').style.display = '';
            updateBulkButton();

            // Listen for checkbox changes
            $('bulk-list').addEventListener('change', function (e) {
                if (e.target.id === 'bulk-select-all') {
                    var checked = e.target.checked;
                    var boxes = document.querySelectorAll('.bulk-check[data-bulk-idx]');
                    for (var i = 0; i < boxes.length; i++) boxes[i].checked = checked;
                }
                if (e.target.classList.contains('bulk-check')) updateBulkButton();
            });
        }).catch(function (err) {
            toast('Scan error: ' + err.message, 'error');
        }).finally(function () {
            btn.disabled = false;
            btn.textContent = 'Scan Folder';
        });
    });
    $('btn-bulk-start').addEventListener('click', function () {
        var path = $('bulk-path').value.trim();
        if (!path || !bulkScanResults.length) return;

        // Collect only checked songs
        var songSettings = [];
        document.querySelectorAll('.bulk-check[data-bulk-idx]:checked').forEach(function (cb) {
            var idx = parseInt(cb.dataset.bulkIdx);
            var s = bulkScanResults[idx];
            var typeEl = document.querySelector('[data-bulk-type="' + idx + '"]');
            var genreEl = document.querySelector('[data-bulk-genre="' + idx + '"]');
            var langEl = document.querySelector('[data-bulk-lang="' + idx + '"]');
            songSettings.push({
                name: s.name,
                songType: typeEl ? typeEl.value : '0012',
                genre: genreEl ? genreEl.value : '',
                language: langEl ? langEl.value : '0012',
            });
        });

        if (!songSettings.length) { toast('No songs selected', 'error'); return; }
        if (!confirm('Import ' + songSettings.length + ' songs? This will create HMC files and update the database.')) return;

        var btn = this;
        btn.disabled = true;
        btn.textContent = 'Importing...';
        $('bulk-progress').style.display = '';
        $('bulk-status').textContent = 'Import in progress...';

        // Send with per-song settings as JSON body
        api('POST', '/api/import?path=' + encodeURIComponent(path), songSettings).then(function (data) {
            var msg = data.imported + ' imported, ' + data.skipped + ' skipped';
            if (data.errors && data.errors.length) {
                msg += '\nErrors: ' + data.errors.join(', ');
            }
            toast(data.imported + ' songs imported');
            // Reset and hide the bulk import form
            $('bulk-import-form').style.display = 'none';
            $('bulk-preview').style.display = 'none';
            $('bulk-progress').style.display = 'none';
            $('bulk-list').innerHTML = '';
            $('bulk-path').value = '';
            $('bulk-count').textContent = '';
            bulkScanResults = [];
            btn.disabled = true;
            btn.textContent = 'Import';
            loadSongs();
        }).catch(function (err) {
            $('bulk-status').textContent = 'Import failed: ' + err.message;
            toast('Import error: ' + err.message, 'error');
            btn.disabled = false;
            btn.textContent = 'Import';
        });
    });
    $('btn-song-cancel').addEventListener('click', function () {
        $('song-upload-form').style.display = 'none';
    });
    function uploadSong(replaceId) {
        var mp3 = $('song-mp3').files[0];
        var title = $('song-add-title').value.trim();
        var artist = $('song-add-artist').value.trim();
        var fd = new FormData();
        fd.append('mp3', mp3);
        var cdg = $('song-cdg').files[0];
        if (cdg) fd.append('cdg', cdg);
        fd.append('title', title);
        fd.append('artist', artist);
        fd.append('songType', $('song-add-type').value);
        fd.append('genre', $('song-add-genre').value);
        fd.append('language', $('song-add-lang').value);
        var url = '/api/songs';
        if (replaceId) url += '?replaceId=' + replaceId;
        var btn = $('btn-song-submit');
        btn.disabled = true;
        btn.textContent = 'Uploading...';
        api('POST', url, fd).then(function () {
            toast(replaceId ? 'Song replaced' : 'Song added');
            $('song-upload-form').style.display = 'none';
            $('song-mp3').value = '';
            $('song-cdg').value = '';
            $('song-add-title').value = '';
            $('song-add-artist').value = '';
            $('song-add-genre').value = '';
            $('song-add-lang').value = '';
            loadSongs();
        }).catch(function (err) { toast(err.message, 'error'); }).finally(function () {
            btn.disabled = false;
            btn.textContent = 'Upload Song';
        });
    }

    function showDuplicateDialog(dupData, onAddNew, onReplace) {
        var overlay = document.createElement('div');
        overlay.className = 'confirm-overlay';
        overlay.innerHTML = '<div class="confirm-box">' +
            '<p>Possible duplicate found:</p>' +
            '<p><strong>' + esc(dupData.title) + '</strong><br>' + esc(dupData.artist) + '<br>' +
            '<span style="color:var(--text2);font-size:12px">Song #' + dupData.songNo + '</span></p>' +
            '<div class="card-actions" style="flex-direction:column;gap:8px">' +
            '<button class="btn btn-primary" data-dup="new" style="width:100%">Add as New Song</button>' +
            '<button class="btn btn-danger" data-dup="replace" style="width:100%">Replace Existing (#' + dupData.songNo + ')</button>' +
            '<button class="btn" data-dup="cancel" style="width:100%">Cancel</button>' +
            '</div></div>';
        document.body.appendChild(overlay);
        overlay.addEventListener('click', function (e) {
            var action = e.target.dataset.dup;
            if (action === 'new') {
                overlay.remove();
                onAddNew();
            } else if (action === 'replace') {
                overlay.remove();
                onReplace(dupData.songNo);
            } else if (action === 'cancel' || e.target === overlay) {
                overlay.remove();
            }
        });
    }

    $('btn-song-submit').addEventListener('click', function () {
        var mp3 = $('song-mp3').files[0];
        if (!mp3) { toast('MP3 file is required', 'error'); return; }
        var title = $('song-add-title').value.trim();
        var artist = $('song-add-artist').value.trim();
        if (!title || !artist) { toast('Title and Artist are required', 'error'); return; }

        // Check for duplicates before uploading
        var params = new URLSearchParams();
        params.set('title', title);
        params.set('artist', artist);
        api('GET', '/api/songs/check-duplicate?' + params.toString()).then(function (data) {
            if (data.duplicate) {
                showDuplicateDialog(data, function () {
                    uploadSong(0);
                }, function (replaceId) {
                    uploadSong(replaceId);
                });
            } else {
                uploadSong(0);
            }
        }).catch(function () {
            // If duplicate check fails, just proceed with upload
            uploadSong(0);
        });
    });

    // ===== Users =====
    function loadUsers() {
        var params = new URLSearchParams();
        if (state.users.query) params.set('q', state.users.query);
        params.set('limit', PAGE_SIZE);
        params.set('offset', state.users.offset);
        userList.innerHTML = '<div class="loading">Loading user media...</div>';
        api('GET', '/api/users?' + params.toString()).then(function (data) {
            state.users.items = data.songs || data.users || [];
            state.users.total = data.total || 0;
            renderUsers();
            renderUserPagination();
            userCount.textContent = state.users.total + ' item' + (state.users.total !== 1 ? 's' : '') + ' found';
        }).catch(function (err) {
            userList.innerHTML = '<div class="empty-state">Error: ' + esc(err.message) + '</div>';
            userCount.textContent = '';
        });
    }

    function renderUsers() {
        if (!state.users.items.length) {
            userList.innerHTML = '<div class="empty-state">No user media found.</div>';
            return;
        }
        var html = '';
        state.users.items.forEach(function (u) {
            var isExpanded = state.users.expandedId === u.songNo;
            html += '<div class="song-row' + (isExpanded ? ' expanded' : '') + '" data-uid="' + u.songNo + '">';
            html += '<span class="song-number">' + esc(String(u.songNo)) + '</span>';
            html += '<div class="song-info"><div class="song-title">' + esc(u.title) + '</div>';
            html += '<div class="song-artist">' + esc(u.artist) + '</div></div>';
            if (u.filePath) html += '<div class="song-badges"><span class="badge badge-genre">' + esc(u.filePath.split('/').pop()) + '</span></div>';
            html += '<button class="song-delete" data-udel="' + u.songNo + '" title="Delete">&times;</button>';
            html += '</div>';
            if (isExpanded) {
                html += renderUserEditor(u);
            }
        });
        userList.innerHTML = html;
    }

    function renderUserEditor(u) {
        var html = '<div class="inline-editor">';
        html += '<div class="editor-fields">';
        html += '<div class="editor-field"><label>Title</label>';
        html += '<input type="text" data-ukey="title" value="' + esc(u.title || '').replace(/"/g, '&quot;') + '"></div>';
        html += '<div class="editor-field"><label>Artist</label>';
        html += '<input type="text" data-ukey="artist" value="' + esc(u.artist || '').replace(/"/g, '&quot;') + '"></div>';
        html += '</div>';
        html += '<div class="editor-actions">';
        html += '<button class="btn btn-small" data-action="cancel-uedit">Cancel</button>';
        html += '<button class="btn btn-primary btn-small" data-action="save-uedit" data-uid="' + u.songNo + '">Save</button>';
        html += '</div></div>';
        return html;
    }

    userList.addEventListener('click', function (e) {
        // Delete
        var delBtn = e.target.closest('[data-udel]');
        if (delBtn) {
            e.stopPropagation();
            var id = Number(delBtn.dataset.udel);
            showConfirm('Delete user media #' + id + '?', function () {
                api('DELETE', '/api/users?id=' + id).then(function () {
                    toast('User media deleted');
                    loadUsers();
                }).catch(function (err) { toast(err.message, 'error'); });
            });
            return;
        }

        // Cancel edit
        if (e.target.dataset.action === 'cancel-uedit') {
            state.users.expandedId = null;
            renderUsers();
            return;
        }

        // Save edit
        if (e.target.dataset.action === 'save-uedit') {
            var songNo = Number(e.target.dataset.uid);
            var editor = e.target.closest('.inline-editor');
            var body = { songNo: songNo };
            editor.querySelectorAll('[data-ukey]').forEach(function (inp) {
                body[inp.dataset.ukey] = inp.value;
            });
            api('PUT', '/api/users', body).then(function () {
                toast('User media updated');
                state.users.expandedId = null;
                loadUsers();
            }).catch(function (err) { toast(err.message, 'error'); });
            return;
        }

        // Row click → expand
        var row = e.target.closest('.song-row');
        if (!row || !row.dataset.uid) return;
        var rid = Number(row.dataset.uid);
        state.users.expandedId = state.users.expandedId === rid ? null : rid;
        renderUsers();
    });

    function renderUserPagination() {
        renderPagination(userPagination, state.users.total, state.users.offset, function (off) {
            state.users.offset = off;
            state.users.expandedId = null;
            loadUsers();
        });
    }

    userSearch.addEventListener('input', debounce(function () {
        state.users.query = userSearch.value.trim();
        state.users.offset = 0;
        state.users.expandedId = null;
        loadUsers();
    }, DEBOUNCE_MS));

    // ===== Add User Media =====
    $('btn-add-user').addEventListener('click', function () {
        var form = $('user-upload-form');
        form.style.display = form.style.display === 'none' ? '' : 'none';
    });
    $('btn-user-cancel').addEventListener('click', function () {
        $('user-upload-form').style.display = 'none';
    });
    $('btn-user-submit').addEventListener('click', function () {
        var file = $('user-file').files[0];
        if (!file) { toast('File is required', 'error'); return; }
        var title = $('user-add-title').value.trim();
        var artist = $('user-add-artist').value.trim();
        if (!title || !artist) { toast('Title and Artist are required', 'error'); return; }
        var fd = new FormData();
        fd.append('file', file);
        fd.append('title', title);
        fd.append('artist', artist);
        var btn = $('btn-user-submit');
        btn.disabled = true;
        btn.textContent = 'Uploading...';
        api('POST', '/api/users', fd).then(function () {
            toast('User media added');
            $('user-upload-form').style.display = 'none';
            $('user-file').value = '';
            $('user-add-title').value = '';
            $('user-add-artist').value = '';
            loadUsers();
        }).catch(function (err) { toast(err.message, 'error'); }).finally(function () {
            btn.disabled = false;
            btn.textContent = 'Upload';
        });
    });

    // ===== Pagination Helper =====
    function renderPagination(container, total, offset, onChange) {
        var pages = Math.ceil(total / PAGE_SIZE);
        if (pages <= 1) { container.innerHTML = ''; return; }
        var current = Math.floor(offset / PAGE_SIZE);
        var html = '';
        html += '<button' + (current === 0 ? ' disabled' : '') + ' data-page="0" title="First page">&laquo;&laquo;</button>';
        html += '<button' + (current === 0 ? ' disabled' : '') + ' data-page="' + (current - 1) + '" title="Previous page">&laquo;</button>';

        var start = Math.max(0, current - 3);
        var end = Math.min(pages, start + 7);
        if (end - start < 7) start = Math.max(0, end - 7);

        for (var i = start; i < end; i++) {
            html += '<button class="' + (i === current ? 'active' : '') + '" data-page="' + i + '">' + (i + 1) + '</button>';
        }

        html += '<button' + (current >= pages - 1 ? ' disabled' : '') + ' data-page="' + (current + 1) + '" title="Next page">&raquo;</button>';
        html += '<button' + (current >= pages - 1 ? ' disabled' : '') + ' data-page="' + (pages - 1) + '" title="Last page">&raquo;&raquo;</button>';
        container.innerHTML = html;

        container.onclick = function (e) {
            var btn = e.target.closest('button[data-page]');
            if (!btn || btn.disabled) return;
            onChange(Number(btn.dataset.page) * PAGE_SIZE);
        };
    }

    // ===== Backup =====
    $('btn-backup-db').addEventListener('click', function () {
        var statusEl = $('backup-db-status');
        var btn = $('btn-backup-db');
        btn.disabled = true;
        statusEl.textContent = 'Backing up databases...';
        statusEl.className = 'backup-status in-progress';
        api('POST', '/api/backup', { mode: 'db', path: ($('backup-path').value.trim() || '') }).then(function (res) {
            statusEl.textContent = 'Database backup complete.' + (res && res.path ? ' Saved to: ' + res.path : '');
            statusEl.className = 'backup-status success';
            toast('Database backup complete');
        }).catch(function (err) {
            statusEl.textContent = 'Backup failed: ' + err.message;
            statusEl.className = 'backup-status error';
            toast(err.message, 'error');
        }).finally(function () { btn.disabled = false; });
    });

    $('btn-backup-full').addEventListener('click', function () {
        showConfirm('Full backup may take a long time and require significant disk space. Continue?', function () {
            var statusEl = $('backup-full-status');
            var btn = $('btn-backup-full');
            btn.disabled = true;
            statusEl.textContent = 'Running full backup... This may take a while.';
            statusEl.className = 'backup-status in-progress';
            api('POST', '/api/backup', { mode: 'full', path: ($('backup-path').value.trim() || '') }).then(function (res) {
                statusEl.textContent = 'Full backup complete.' + (res && res.path ? ' Saved to: ' + res.path : '');
                statusEl.className = 'backup-status success';
                toast('Full backup complete');
            }).catch(function (err) {
                statusEl.textContent = 'Backup failed: ' + err.message;
                statusEl.className = 'backup-status error';
                toast(err.message, 'error');
            }).finally(function () { btn.disabled = false; });
        });
    });

    // ===== Export =====
    $('btn-export').addEventListener('click', function () {
        var fmt = $('export-format').value;
        window.open('/api/export?format=' + encodeURIComponent(fmt), '_blank');
    });

    // ===== Settings =====
    function loadStats() {
        api('GET', '/api/stats').then(function (data) {
            $('info-mode').textContent = data.mode || '--';
            $('info-target').textContent = data.target || '--';
            $('info-songs').textContent = data.songCount != null ? String(data.songCount) : '--';
            $('info-users').textContent = data.userCount != null ? String(data.userCount) : '--';
            var dbEl = $('info-db-status');
            var isDirty = data.dbStatus === 'dirty';
            var isClean = data.dbStatus === 'clean';
            dbEl.textContent = isDirty ? 'modified - save state to disk before exit' : data.dbStatus || '--';
            dbEl.className = 'info-value' + (isClean ? ' status-ok' : isDirty ? ' status-warn' : data.dbStatus === 'error' ? ' status-err' : '');
            // Update header status
            var dot = $('status-dot');
            var txt = $('status-text');
            var modeLabel = (data.mode || 'Connected') + ' - ' + (data.target || '');
            if (isClean || isDirty) {
                dot.className = 'status-dot ' + (isDirty ? 'dirty' : 'connected');
                txt.textContent = modeLabel + (isDirty ? ' [modified]' : '');
            } else {
                dot.className = 'status-dot disconnected';
                txt.textContent = data.dbStatus || 'Disconnected';
            }
        }).catch(function () {
            $('status-dot').className = 'status-dot disconnected';
            $('status-text').textContent = 'Connection error';
        });
    }

    $('btn-save-db').addEventListener('click', function () {
        var btn = $('btn-save-db');
        btn.disabled = true;
        btn.textContent = 'Saving...';
        api('POST', '/api/save').then(function () {
            toast('Changes saved');
            loadStats();
        }).catch(function (err) {
            toast(err.message, 'error');
        }).finally(function () {
            btn.disabled = false;
            btn.textContent = 'Save Changes';
        });
    });

    // ===== Confirm Dialog =====
    function showConfirm(msg, onConfirm) {
        var overlay = document.createElement('div');
        overlay.className = 'confirm-overlay';
        overlay.innerHTML = '<div class="confirm-box">' +
            '<p>' + esc(msg) + '</p>' +
            '<div class="card-actions">' +
            '<button class="btn" data-confirm="no">Cancel</button>' +
            '<button class="btn btn-danger-filled" data-confirm="yes">Confirm</button>' +
            '</div></div>';
        document.body.appendChild(overlay);
        overlay.addEventListener('click', function (e) {
            if (e.target.dataset.confirm === 'yes') {
                overlay.remove();
                onConfirm();
            } else if (e.target.dataset.confirm === 'no' || e.target === overlay) {
                overlay.remove();
            }
        });
    }

    // ===== Init =====
    loadStats();
    loadSongs();

})();
