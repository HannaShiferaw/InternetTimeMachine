I wanted a way to look back at how a website used to look, so I built this one. You save a snapshot of a site on a date — the address, a title, what it looked like, and what had changed — and later you can search your snapshots and see them as a timeline by year.

It is honest about what it is. It does not download a website and it does not crawl the web, so it never pretends to have an old copy of a page. For the real old page, each snapshot has a link to the Wayback Machine, the public archive, for that date. Open that link and the archive shows you what it saved, or tells you it has nothing for that date.

It runs with just Go, nothing else to install, and no database to set up. Your snapshots are saved in a file, so they are still there when you come back later. Start it with go run, open it in your browser, and save your first snapshot. I put four in to start with, so you can see how the timeline works, and you can delete them if you want.

This is a small personal tool, not a big archive, but it is a real one you can run.
