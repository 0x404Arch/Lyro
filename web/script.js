(function () {
  var output = document.getElementById("out");
  var input = document.getElementById("in");
  var shell = document.getElementById("sh");
  var player = document.getElementById("tui");
  var screen = document.getElementById("screen");
  var progress = document.getElementById("pb");
  var progressFill = document.getElementById("pf");
  var lyricsBox = document.getElementById("lb");
  var currentTime = document.getElementById("cur");
  var playPauseButton = document.getElementById("pp");
  var status = document.getElementById("stt");
  var installCopyButton = document.getElementById("copy");
  var installCopyLabel = document.getElementById("copy-label");
  var toastElement = document.getElementById("toast");

  var lyrics = [
    [2, "Neon on the wet street, I'm typing in the dark"],
    [7, "One link in my clipboard, one small spark"],
    [12, "Resolve it, resolve it, let the metadata flow"],
    [17, "Find the words I've been missing, let the verses show"],
    [null, ""],
    [24, "Scroll me through the chorus, line by line"],
    [29, "Every key a heartbeat, every prompt a sign"],
    [34, "I don't need a window, I don't need a screen"],
    [39, "Just a cursor and a melody in green"],
    [null, ""],
    [46, "Midnight terminal, keep the lights low"],
    [51, "Midnight terminal, let the verses glow"],
    [56, "Pipe it through the night and I'll follow where you go"],
    [61, "Midnight terminal, midnight terminal"],
    [null, ""],
    [70, "Press q when the last line fades"],
    [75, "Leave the cursor blinking where the music played"],
  ];

  var duration = 200;
  var position = 0;
  var playing = false;
  var playerOpen = false;
  var manualScrollUntil = 0;
  var commandHistory = [];
  var historyIndex = 0;
  var lyricLines = [];
  var toastTimer;
  var seekInProgress = false;

  function addLine(html, className) {
    var line = document.createElement("div");
    line.className = "ln " + (className || "");
    line.innerHTML = html;
    output.appendChild(line);
    shell.scrollTop = shell.scrollHeight;
    return line;
  }

  function escapeHTML(value) {
    return value.replace(/[&<>]/g, function (character) {
      return {
        "&": "&amp;",
        "<": "&lt;",
        ">": "&gt;",
      }[character];
    });
  }

  function printBanner() {
    addLine(
      '<span class="k">Lyro</span> <span class="m">— a preview of the CLI</span>',
    );
    addLine(
      '<span class="m">Type</span> lyro <span class="m">to preview the player concept, or</span> help <span class="m">for commands.</span>',
    );
    addLine("");
  }

  function printHelp() {
    addLine(
      '<span class="k">lyro</span>            preview the future player interface',
    );
    addLine(
      '<span class="k">lyro "&lt;url&gt;"</span>    resolve metadata for a YouTube / YouTube Music link',
    );
    addLine('<span class="k">lyro --version</span> print the version');
    addLine('<span class="k">clear</span>           clear the screen');
  }

  // Shell commands provide a lightweight, local preview of Lyro's CLI.
  function runCommand(rawCommand) {
    var command = rawCommand.trim();
    addLine('<span class="k">~ $</span> ' + escapeHTML(rawCommand));

    if (!command) {
      return;
    }

    commandHistory.push(command);
    historyIndex = commandHistory.length;

    if (command === "clear") {
      output.innerHTML = "";
      return;
    }

    if (
      command === "help" ||
      command === "lyro --help" ||
      command === "lyro -h"
    ) {
      printHelp();
      return;
    }

    if (command === "lyro --version") {
      addLine("lyro v0.1.0");
      return;
    }

    if (command === "lyro") {
      openPlayer();
      return;
    }

    var match = command.match(/^lyro\s+["']?([^"'\s]+)["']?$/);
    if (match) {
      var url = match[1];
      var videoMatch =
        url.match(/[?&]v=([\w-]{6,})/) || url.match(/youtu\.be\/([\w-]{6,})/);
      var videoID = videoMatch && videoMatch[1];

      if (!/youtu/.test(url) || !videoID) {
        addLine("error: not a YouTube or YouTube Music URL", "er");
        return;
      }

      var loadingLine = addLine("Resolving from YouTube…", "m");
      setTimeout(function () {
        loadingLine.remove();
        addLine("Title: Midnight Terminal (Official Audio)");
        addLine("Channel: The Pipe Dreams");
        addLine("Duration: 3:20");
        addLine("Video ID: " + escapeHTML(videoID));
        addLine(
          '<span class="m">Demo only: the Lyro CLI can look up lyrics for this link.</span>',
        );
      }, 700);
      return;
    }

    addLine(
      "lyro-shell: command not found: " +
        escapeHTML(command.split(" ")[0]) +
        '. Try <span class="k">help</span>.',
      "er",
    );
  }

  function formatTime(seconds) {
    seconds = Math.floor(seconds);
    return (
      String(Math.floor(seconds / 60)).padStart(2, "0") +
      ":" +
      String(seconds % 60).padStart(2, "0")
    );
  }

  function initializeLyrics() {
    lyrics.forEach(function (lyric) {
      var line = document.createElement("p");
      line.textContent = lyric[1];

      if (lyric[0] === null) {
        line.className = "sp";
      }

      lyricsBox.appendChild(line);
      lyricLines.push(line);
    });
  }

  function initializeEqualizer() {
    var equalizer = document.getElementById("eq");

    for (var index = 0; index < 12; index++) {
      var bar = document.createElement("s");
      bar.style.animationDelay = (-Math.random()).toFixed(2) + "s";
      bar.style.animationDuration =
        (0.5 + Math.random() * 0.8).toFixed(2) + "s";
      equalizer.appendChild(bar);
    }
  }

  // Keep the mock player, progress bar, and highlighted lyric in sync.
  function renderPlayer() {
    progressFill.style.width = (position / duration) * 100 + "%";
    currentTime.textContent = formatTime(position);
    progress.setAttribute("aria-valuenow", String(Math.round(position)));
    progress.setAttribute("aria-valuetext", formatTime(position));

    var activeLine = -1;
    lyrics.forEach(function (lyric, index) {
      if (lyric[0] !== null && lyric[0] <= position) {
        activeLine = index;
      }
    });

    lyricLines.forEach(function (line, index) {
      line.classList.toggle("on", index === activeLine);
    });

    if (activeLine >= 0 && Date.now() > manualScrollUntil) {
      var lineToCenter = lyricLines[activeLine];
      lyricsBox.scrollTo({
        top:
          lineToCenter.offsetTop -
          lyricsBox.clientHeight / 2 +
          lineToCenter.offsetHeight / 2,
        behavior: "smooth",
      });
    }

    playPauseButton.textContent = playing ? "⏸" : "▶";
    status.textContent = playing ? "● Playing" : "❚❚ Paused";
    player.classList.toggle("paused", !playing);
  }

  function showToast(message) {
    toastElement.textContent = message;
    toastElement.classList.add("on");
    clearTimeout(toastTimer);
    toastTimer = setTimeout(function () {
      toastElement.classList.remove("on");
    }, 1600);
  }

  function openPlayer() {
    playerOpen = true;
    playing = true;
    position = 0;
    player.classList.add("on");
    screen.classList.add("player-open");
    lyricsBox.scrollTop = 0;
    renderPlayer();
    input.blur();
  }

  function closePlayer() {
    playerOpen = false;
    playing = false;
    player.classList.remove("on");
    screen.classList.remove("player-open");
    addLine("lyro exited.", "m");
    input.focus({ preventScroll: true });
  }

  function copyLyrics() {
    var text = lyrics
      .map(function (lyric) {
        return lyric[1];
      })
      .join("\n");

    try {
      navigator.clipboard.writeText(text).then(
        function () {
          showToast("Lyrics copied");
        },
        function () {
          showToast("Copy blocked by browser");
        },
      );
    } catch (error) {
      showToast("Copy blocked by browser");
    }
  }

  function handlePlayerAction(action) {
    if (action === "pp") {
      playing = !playing;
    } else if (action === "prev") {
      position = 0;
    } else if (action === "next") {
      position = 0;
      showToast("Demo has one track");
    } else if (action === "left") {
      position = Math.max(0, position - 10);
    } else if (action === "right") {
      position = Math.min(duration - 1, position + 10);
    } else if (action === "up" || action === "down") {
      manualScrollUntil = Date.now() + 4000;
      lyricsBox.scrollBy({
        top: (action === "up" ? -1 : 1) * 48,
        behavior: "smooth",
      });
    } else if (action === "copy") {
      copyLyrics();
    } else if (action === "quit") {
      closePlayer();
      return;
    }

    renderPlayer();
  }

  function seekFromPointer(event) {
    var bounds = progress.getBoundingClientRect();
    position = Math.max(
      0,
      Math.min(
        duration,
        ((event.clientX - bounds.left) / bounds.width) * duration,
      ),
    );
    renderPlayer();
  }

  // Pointer, keyboard, and button handlers drive the interactive demo.
  progress.addEventListener("pointerdown", function (event) {
    if (event.button !== 0) {
      return;
    }

    seekInProgress = true;
    progress.setPointerCapture(event.pointerId);
    seekFromPointer(event);
  });

  progress.addEventListener("pointermove", function (event) {
    if (seekInProgress) {
      seekFromPointer(event);
    }
  });

  progress.addEventListener("pointerup", function () {
    seekInProgress = false;
  });

  progress.addEventListener("pointercancel", function () {
    seekInProgress = false;
  });

  window.addEventListener("keydown", function (event) {
    if (!playerOpen) {
      return;
    }

    var keyActions = {
      " ": "pp",
      ArrowLeft: "left",
      ArrowRight: "right",
      ArrowUp: "up",
      ArrowDown: "down",
      c: "copy",
      q: "quit",
      Escape: "quit",
    };
    var action = keyActions[event.key];

    if (!action || event.metaKey || event.ctrlKey) {
      return;
    }

    event.preventDefault();
    handlePlayerAction(action);
  });

  player.addEventListener("click", function (event) {
    var button = event.target.closest("[data-k]");
    if (button) {
      handlePlayerAction(button.dataset.k);
    }
  });

  input.addEventListener("keydown", function (event) {
    if (event.key === "Enter") {
      var command = input.value;
      input.value = "";
      runCommand(command);
    } else if (event.key === "ArrowUp" && commandHistory.length) {
      event.preventDefault();
      historyIndex = Math.max(0, historyIndex - 1);
      input.value = commandHistory[historyIndex];
    } else if (event.key === "ArrowDown" && commandHistory.length) {
      event.preventDefault();
      historyIndex = Math.min(commandHistory.length, historyIndex + 1);
      input.value = commandHistory[historyIndex] || "";
    }
  });

  shell.addEventListener("click", function (event) {
    var commandButton = event.target.closest("[data-c]");
    if (commandButton) {
      runCommand(commandButton.dataset.c);
    } else if (!playerOpen) {
      input.focus({ preventScroll: true });
    }
  });

  installCopyButton.addEventListener("click", function () {
    var commands = "go install github.com/0x404Arch/lyro/cmd/lyro@latest";

    try {
      navigator.clipboard.writeText(commands).then(
        function () {
          installCopyLabel.textContent = "Copied";
        },
        function () {
          installCopyLabel.textContent = "Blocked";
        },
      );
    } catch (error) {
      installCopyLabel.textContent = "Blocked";
    }

    setTimeout(function () {
      installCopyLabel.textContent = "Go install";
    }, 1500);
  });

  window.setInterval(function () {
    if (playerOpen && playing) {
      position += 0.25;
      if (position >= duration) {
        position = 0;
      }
      renderPlayer();
    }
  }, 250);

  // Set up the static demo content before accepting shell input.
  initializeLyrics();
  initializeEqualizer();
  printBanner();
})();
