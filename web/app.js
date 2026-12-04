"use strict";
(function () {
	var data = JSON.parse(document.getElementById("data").textContent);

	document.getElementById("map").hidden = false;
	document.querySelector(".filter").hidden = false;

	var AREA = L.latLngBounds([42.20, -83.86], [42.36, -83.60]);
	var map = L.map("map", {
		maxBounds: AREA,
		maxBoundsViscosity: 1.0,
		scrollWheelZoom: false,
		dragging: !L.Browser.mobile
	});
	map.setMinZoom(map.getBoundsZoom(AREA));
	L.tileLayer("https://tile.openstreetmap.org/{z}/{x}/{y}.png", {
		maxZoom: 19,
		attribution: '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors'
	}).addTo(map);

	function esc(s) {
		return String(s).replace(/[&<>"']/g, function (c) {
			return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c];
		});
	}
	function note(s) {
		return s ? '<p class="note"><span class="vh">Note: </span>' + esc(s) + "</p>" : "";
	}

	var units = {};
	data.units.forEach(function (u) {
		if (!u.mobile) (units[u.building] = units[u.building] || []).push(u);
	});

	var markers = {};
	var bounds = [];
	data.buildings.forEach(function (b) {
		if (!b.lat || !AREA.contains([b.lat, b.lon])) return;
		var list = units[b.key] || [];
		var html = "<strong>" + esc(b.name) + "</strong>" +
			(b.address ? "<br>" + esc(b.address) : "") + note(b.note) +
			"<ul>" + list.map(function (u) {
				return "<li>" + esc(u.placement || "(placement not given)") + note(u.note) + "</li>";
			}).join("") + "</ul>";
		markers[b.key] = L.circleMarker([b.lat, b.lon], {
			radius: 6, weight: 1, color: "#000", fillColor: "#d00", fillOpacity: 0.9
		}).bindPopup(html).bindTooltip(esc(b.name) + " (" + list.length + ")").addTo(map);
		bounds.push([b.lat, b.lon]);
	});
	map.fitBounds(bounds, { padding: [10, 10] });

	var bodies = Array.prototype.slice.call(document.querySelectorAll(".campus tbody"));
	bodies.forEach(function (tb) {
		var span = tb.querySelector("span.b");
		if (!span || !markers[tb.dataset.b]) return;
		var a = document.createElement("a");
		a.href = "#map";
		a.className = "b";
		a.textContent = span.textContent;
		span.replaceWith(a);
	});

	document.addEventListener("click", function (e) {
		var a = e.target.closest && e.target.closest("a.b");
		if (!a) return;
		var m = markers[a.closest("tbody").dataset.b];
		if (!m) return;
		map.setView(m.getLatLng(), Math.max(map.getZoom(), 17));
		m.openPopup();
	});

	var q = document.getElementById("q");
	var count = document.getElementById("count");
	var sections = Array.prototype.slice.call(document.querySelectorAll("section.campus"));
	function filter() {
		var s = q.value.trim().toLowerCase();
		var shown = {};
		var n = 0;
		sections.forEach(function (sec) {
			var k = 0;
			sec.querySelector("table").classList.toggle("filtered", !!s);
			sec.querySelectorAll("tbody").forEach(function (tb) {
				var ok = !s || tb.textContent.toLowerCase().indexOf(s) !== -1;
				tb.hidden = !ok;
				tb.classList.toggle("alt", ok && k % 2 === 1);
				if (ok) {
					k++;
					if (tb.dataset.b) shown[tb.dataset.b] = true;
				}
			});
			sec.hidden = k === 0;
			n += k;
		});
		Object.keys(markers).forEach(function (key) {
			if (!s || shown[key]) markers[key].addTo(map); else markers[key].remove();
		});
		count.textContent = s ? n + (n === 1 ? " unit matches" : " units match") : "";
	}
	q.addEventListener("input", filter);
})();
