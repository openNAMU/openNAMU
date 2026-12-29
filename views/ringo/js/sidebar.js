"use strict";

function ringo_do_xss_encode(data) {
    data = data.replace(/'/g, '&#x27;');
    data = data.replace(/"/g, '&quot;');
    data = data.replace(/</g, '&lt;');
    data = data.replace(/>/g, '&gt;');

    return data;
}

function ringo_do_url_encode(data) {
    return encodeURIComponent(data);
}

function ringo_do_url(data) {
    if(typeof window.opennamu_url === 'function') {
        return window.opennamu_url(data);
    }

    return data;
}

function ringo_do_side_button_1() {
    if(temp_save[0] === '') {
        fetch(ringo_do_url("/api/recent_change/10")).then(function(res) {
            return res.json();
        }).then(function(text) {
            let list = Array.isArray(text) ? text : text.data || [];
            let data = '';
            for(let for_a = 0; for_a < list.length; for_a++) {
                if(list[for_a][6] === '') {
                    data += '<a href="' + ringo_do_url('/w/' + ringo_do_url_encode(list[for_a][1])) + '">' + ringo_do_xss_encode(list[for_a][1]) + '</a><br>';
                    data += list[for_a][2] + ' | ' + ringo_do_xss_encode(list[for_a][3]) + '<br>';
                }
            }

            document.getElementById('side_content').innerHTML = data;
            temp_save[0] = data;
        }).catch(function(error) {
            document.getElementById('side_content').innerHTML = 'Error';
        });
    } else {
        document.getElementById('side_content').innerHTML = temp_save[0];
    }
}

function ringo_do_side_button_2() {
    if(temp_save[1] === '') {
        fetch(ringo_do_url("/api/v2/bbs/recent/-1/10")).then(function(res) {
            return res.json();
        }).then(function(text) {
            let list = Array.isArray(text) ? text : text.data || [];
            let data = '';
            for(let for_a = 0; for_a < list.length; for_a++) {
                data += '<a href="' + ringo_do_url('/bbs/w/-1/' + ringo_do_url_encode(list[for_a][3])) + '">' + ringo_do_xss_encode(list[for_a][1]) + '</a><br>';
                data += list[for_a][2] + ' | ' + ringo_do_xss_encode(list[for_a][5]) +'<br>';
            }

            document.getElementById('side_content').innerHTML = data;
            temp_save[1] = data;
        }).catch(function(error) {
            document.getElementById('side_content').innerHTML = 'Error';
        });
    } else {
        document.getElementById('side_content').innerHTML = temp_save[1];
    }
}

function ringo_do_side_button_3() {
    if(temp_save[2] === '') {
        fetch(ringo_do_url("/api/v2/bbs/main")).then(function(res) {
            return res.json();
        }).then(function(data) {
            let end_data = '';

            let text = data['data'];
            for(let for_a = 0; for_a < text.length; for_a++) {
                end_data += '<a href="' + ringo_do_url('/bbs/w/' + text[for_a].set_id + '/' + text[for_a].set_code) + '">' + ringo_do_xss_encode(text[for_a].title) + '</a><br>';
                end_data += text[for_a].date + ' | ' + ringo_do_xss_encode(text[for_a].user_id) +'<br>';
            }

            document.getElementById('side_content').innerHTML = end_data;
            temp_save[2] = end_data;
        });
    } else {
        document.getElementById('side_content').innerHTML = temp_save[2];
    }
}

let temp_save = ['', '', ''];

window.addEventListener('DOMContentLoaded', function() {
    if(document.getElementById("side_button_1")) {
        document.getElementById("side_button_1").addEventListener("click", ringo_do_side_button_1);
        document.getElementById("side_button_2").addEventListener("click", ringo_do_side_button_2);
        document.getElementById("side_button_3").addEventListener("click", ringo_do_side_button_3);

        if(window.localStorage.getItem('main_css_off_sidebar') && window.localStorage.getItem('main_css_off_sidebar') === '0') {
            ringo_do_side_button_1();
        }
    }
});
