"use strict";

let shortcut_key_list = {};

function shortcut_url(data) {
    if(typeof window.opennamu_url === 'function') {
        return window.opennamu_url(data);
    }

    return data;
}

function shortcut_get_pathname() {
    let pathname = window.location.pathname;
    let base_path = '';
    if(typeof window.OpenNAMUBasePath === 'string' && window.OpenNAMUBasePath !== '' && window.OpenNAMUBasePath !== '/') {
        base_path = window.OpenNAMUBasePath;
    }

    if(base_path !== '' && (pathname === base_path || pathname.indexOf(base_path + '/') === 0)) {
        pathname = pathname.substring(base_path.length);
        if(pathname === '') {
            pathname = '/';
        }
    }

    return pathname;
}

window.addEventListener("keyup", e => {
    delete shortcut_key_list[e.code];
});
window.addEventListener("blur", () => {
    shortcut_key_list = {};
});
document.addEventListener("visibilitychange", () => {
    if(document.hidden) {
        shortcut_key_list = {};
    }
});

window.addEventListener("keydown", e => {
    let shortcut_check = e.target.tagName.toLowerCase();
    if(shortcut_check === 'input' || shortcut_check === 'textarea' || e.target.closest('#opennamu_monaco_editor') !== null) {
        return;
    } else if(e.repeat) {
        return;
    }

    if(e.ctrlKey || e.metaKey || e.altKey) {
        return;
    }

    shortcut_key_list[e.code] = 1;
    if(Object.keys(shortcut_key_list).length === 1) {
        let doc_shortcut = /^\/(w|w_from|history|edit|acl|xref)\//i;

        if(shortcut_key_list['KeyF'] === 1) {
            window.location.href = shortcut_url('/');
        } else if(shortcut_key_list['KeyC'] === 1) {
            window.location.href = shortcut_url('/recent_change');
        } else if(shortcut_key_list['KeyD'] === 1) {
            window.location.href = shortcut_url('/bbs/in/-1');
        } else if(shortcut_key_list['KeyA'] === 1) {
            window.location.href = shortcut_url('/random');
        }

        let current_pathname = shortcut_get_pathname();
        if(current_pathname.match(doc_shortcut)) {
            let doc_href = current_pathname.replace(doc_shortcut, '');
            
            if(shortcut_key_list['KeyW'] === 1) {
                window.location.pathname = shortcut_url('/w/' + doc_href);
            } else if(shortcut_key_list['KeyE'] === 1) {
                window.location.pathname = shortcut_url('/edit/' + doc_href);
            } else if(shortcut_key_list['KeyH'] === 1) {
                window.location.pathname = shortcut_url('/history/' + doc_href);
            }
        }
    }
});
