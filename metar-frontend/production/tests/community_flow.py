"""Full production shell flow, synthetic fixtures only. Arguments: path to a fresh build, optional screenshot folder."""

from pathlib import Path as P
import argparse
import asyncio
import time
import urllib.parse as u
from playwright.async_api import async_playwright

TITLE = [
    "本周社区更新：一起来创作，分享与交流",
    "如何用 Codex 整理一个不断增长的项目？",
    "用一下午做了一款开源的本地笔记工具",
    "从零搭建可重复的模型评测流程",
    "值得收藏的开发工具与学习资源",
    "你在用哪一种编辑器？",
    "聊聊最近读过的技术博客",
    "如何选择适合自己团队的开发工具",
    "工作流复盘：从原始需求到交付文档",
    "我用开源工具搭建了一个写作助手",
    "怎样为长任务拆分阶段？",
    "给新成员的入门手册",
]
KINDS = [
    "discussion",
    "help",
    "project",
    "tutorial",
    "resource",
    "poll",
    "discussion",
    "tutorial",
    "resource",
    "project",
    "help",
    "discussion",
]
TAGS = [
    ("announcement", "社区公告"),
    ("develop", "开发实践"),
    ("project", "开源作品"),
    ("wiki", "知识库"),
    ("resource", "资源分享"),
    ("gossip", "随便聊聊"),
    ("square", "广场"),
    ("model", "模型测评"),
    ("news", "行业资讯"),
]
labels = [
    {
        "slug_name": s,
        "display_name": n,
        "id": str(i + 1),
        "tag_id": str(i + 1),
        "count": 5,
    }
    for i, (s, n) in enumerate(TAGS)
]
users = [
    dict(
        id=str(i + 1),
        username=name,
        display_name=text,
        status="normal",
        mail_status=1,
        role_id=1,
    )
    for i, (name, text) in enumerate(
        [
            ("Lin", "青林"),
            ("May", "小满"),
            ("Nori", "北岛"),
            ("Leaf", "青叶"),
            ("Chen", "知远"),
        ]
    )
]
profile = dict(
    milestones={
        "posts": 20,
        "accepted": 4,
        "collections": 118,
        "columns": 1,
        "projects": 3,
    },
    **users[0],
    background="forest",
    level=12,
    signature="用 AI 做一些有趣的小东西。",
    followers=34,
    featured=[dict(id="103", title=TITLE[2])],
    badges=[],
    options=[],
    columns=[],
    version=1,
    badge_mode="auto",
)
works = [
    dict(
        id=str(n + 1),
        title=title,
        entry=dict(
            kind="project",
            work_type=k,
            topic=topic,
            relation="self",
            summary=desc,
            release_version="1." + str(n),
            pricing="free",
            tech_stack=stack,
        ),
        author=users[0],
        status="published",
        has_published=True,
        version=1,
    )
    for n, (title, k, topic, desc, stack) in enumerate(
        [
            (
                "青叶笔记",
                "tool",
                "build",
                "把零散的 Markdown 笔记整理成可检索的本地知识库。",
                "TypeScript · SQLite",
            ),
            (
                "图像提示词工作台",
                "workflow",
                "automation",
                "生成联想词和色彩组合，检查多张图之间的风格差异。",
                "Python",
            ),
            (
                "模型评测练习册",
                "model_practice",
                "research",
                "用相同的题集记录不同模型的表现，附可复现的评测流程。",
                "Jupyter Notebook",
            ),
        ]
    )
]


def question(i):
    n = i % len(TITLE)
    return dict(
        id=str(101 + i),
        title=TITLE[n],
        metar_kind=KINDS[n],
        description="整理了近期的开发笔记、示例与使用心得，欢迎分享你的实践经验。",
        user_info=users[n % 5],
        participants=users[n % 5 :][:3],
        tags=[labels[n if n < 9 and (i == 0 or n) else 1]],
        pin=2 if i == 0 else 1,
        answer_count=i % 6,
        comments=dict(count=(i * 7) % 13, name="青叶", text=["谢谢，已收藏。", "写好进度后，再打开就能继续上次的工作了。", "能按创建时间筛选笔记吗？", "补充一下：别忘了把测试数据也存下来。", "刚试过这个方法，问题解决了。", "我更习惯用终端，切换项目很方便。"][i % 6],
                      comment_id="k3", answer_id="a2", at=int(time.time())-120),
        accepted_answer_id="0",
        view_count=400 - i,
        created_at=int(time.time()) - 3600 * (i + 1),
        show=1,
        status=1,
    )


def result(i):
    return dict(
        object_type="question",
        object=dict(
            id=str(i + 1),
            title=f"API 接入与调试 · 第 {i + 1} 篇",
            excerpt="整理 API 调用实践与经验，记录常见问题的解决步骤。",
            created_at=int(time.time()) - 3600,
            user_info=users[i % 5],
            tags=labels[1:2],
        ),
    )


async def run(build, shots):
    if shots:
        shots.mkdir(parents=True, exist_ok=True)
    origin = "https://metar-shell.invalid"
    errors = []
    calls = []
    flags = {"member": True, "slow": True}
    gate = asyncio.Event()
    tags_requested = asyncio.Event()
    async with async_playwright() as p:
        browser = await p.chromium.launch(headless=True)
        page = await browser.new_page(
            viewport={"width": 1440, "height": 900},
            service_workers="block",
            locale="zh-CN",
        )
        page.set_default_timeout(6500)
        page.on("pageerror", lambda err: errors.append(type(err).__name__))

        async def deliver(route, request):
            url = u.urlsplit(request.url)
            path = url.path
            query = dict(u.parse_qsl(url.query))
            typ = request.resource_type
            if request.method != "GET" or url.hostname != "metar-shell.invalid":
                return await route.abort()
            if typ == "document":
                if path.startswith("/questions/"):
                    return await route.fulfill(
                        content_type="text/html",
                        body='<main id="native">Native post</main>',
                    )
                return await route.fulfill(
                    path=build / "index.html", content_type="text/html; charset=utf-8"
                )
            if path == "/metar-runtime-config.js":
                return await route.fulfill(
                    path=build / "runtime-config.js",
                    content_type="application/javascript; charset=utf-8",
                )
            if path.startswith("/metar-assets/"):
                f = build / "assets" / P(path).name
                if not f.is_file():
                    errors.append("asset:" + f.name)
                    return await route.abort()
                return await route.fulfill(
                    path=f,
                    content_type={
                        ".js": "application/javascript",
                        ".css": "text/css",
                        ".svg": "image/svg+xml",
                    }.get(f.suffix, "image/jpeg"),
                )
            if typ == "image":
                return await route.abort()
            data = {}
            status = 200
            if path.endswith("/user/info"):
                if flags["member"]:
                    data = users[0]
                else:
                    status = 401
                    data = None
            elif path.endswith("/question/page"):
                calls.append(("feed", query))
                first = (int(query.get("page", 1)) - 1) * int(
                    query.get("page_size", 20)
                )
                n = int(query.get("page_size", 20))
                data = {
                    "list": [question(i) for i in range(first, min(64, first + n))],
                    "count": 64,
                }
                if query.get("metar_kind"):
                    data = {
                        "list": [
                            question(1)
                            | {"id": str(101 + i), "metar_kind": query["metar_kind"]}
                            for i in range(first, min(64, first + n))
                        ],
                        "count": 64,
                    }
            elif path.endswith("/search"):
                calls.append(("search", query))
                first = (int(query.get("page", 1)) - 1) * 30
                data = {
                    "list": [result(i) for i in range(first, min(64, first + 30))],
                    "count": 64,
                }
            elif path.endswith("/tags/page"):
                if flags["slow"]:
                    tags_requested.set()
                    await gate.wait()
                data = {"list": labels, "count": len(labels)}
            elif path.endswith("/metar/taxonomy/order"):
                data = {
                    "version": 1,
                    "categories": [],
                    "tags": [t["slug_name"] for t in labels],
                }
            elif path.endswith("/siteinfo"):
                data = {"site_write": {"recommend_tags": labels[:4]}}
            elif path.endswith("/tags"):
                data = labels
            elif path.endswith("/tags/following"):
                data = [labels[1]]
            elif path.endswith("/metar/ads"):
                data = []
            elif path.endswith("/metar/chat/topics"):
                assert len(query["ids"].split(",")) <= 50
                data = {"102": 3} if "102" in query["ids"].split(",") else {}
            elif path.endswith("/notification/status"):
                data = {"inbox": 2}
            elif path.endswith("/notification/page"):
                data = {"list": [{"id": "1", "notification_kind": "notification.action.reply_to_you",
                    "notification_action": "回复了你的评论", "user_info": users[2], "update_time": int(time.time())-62,
                    "object_info": {"object_type": "comment", "title": TITLE[1], "object_map": {
                        "question":"102", "answer":"a2", "comment":"k3", "comment_preview":"新对话里读一下项目笔记就可以。"}}}]}
            elif path.endswith("/metar/chat/topic-notices"):
                data = {"count":1,"items":[{"kind":"mention","question_id":"102","seq":2,
                    "created_at":int(time.time())-220,"sender":"小满","title":TITLE[1]}]}
            elif path.endswith("/metar/chat/messages"):
                data = {
                    "room": {"kind": "lobby"},
                    "speakers": 2,
                    "messages": [],
                    "cursor": 3,
                    "has_more": False,
                }
                if "version" not in query:
                    data["messages"] = [dict(seq=n+1, body=body, version=n+1, created_at=int(time.time())-300+n*45,
                        sender=users[n], question_id="102", question_title=TITLE[1]) for n,body in enumerate([
                        "换了一个窗口，之前的工作要怎么接着做？", "我一般把进度写到项目笔记里，每次新对话先读一下。", "试过了，确实可以，谢谢！"])]
                if query.get("question_id") == "102":
                    data["topic"] = dict(id="102", title=TITLE[1], count=3, speakers=3)
            elif path.endswith(("/creators/profile", "/creators/studio")):
                data = profile
            elif path.endswith(("/spotlight/profile", "/spotlight/studio")):
                data = {
                    "username": "Lin",
                    "items": [{"id": "9", "title": "社区创作挑战", "art": "game"}],
                    "ids": ["9"],
                    "version": 1,
                }
            elif path.endswith("/spotlight/games"):
                data = {"items": [], "next": 0}
            elif path.endswith("/creators/state"):
                data = {"self": True, "following": False}
            elif path.endswith("/creators/library"):
                data = {
                    "items": [
                        {
                            "id": "1",
                            "name": "日常创作",
                            "description": "近期实践",
                            "author": users[0],
                            "count": 1,
                            "subscribers": 2,
                        }
                    ],
                    "more": False,
                }
            elif path.endswith("/creators/column"):
                data = {
                    "author": users[0],
                    "id": "1",
                    "name": "日常创作",
                    "posts": profile["featured"],
                }
            elif path.endswith("/creators/bookmarks"):
                data = {"folders": [], "items": [], "more": False}
            elif "/creators/" in path:
                data = {"items": [], "more": False}
            elif path.endswith("/marketplace/items"):
                data = {"items": works, "page": 1, "page_size": 20, "count": len(works)}
            elif path.endswith("/badge/user/awards"):
                data = []
            else:
                status = 404
            return await route.fulfill(status=status, json={"data": data})

        await page.route("**/*", deliver)

        async def visit(url, sel):
            await page.goto(origin + url, wait_until="domcontentloaded")
            await page.locator(sel).first.wait_for(state="attached")
            await page.wait_for_timeout(300)

        async def shot(name):
            await page.evaluate("document.fonts.ready")
            await page.wait_for_timeout(120)
            assert not await page.locator('.prod-error, [data-cr="reload"]').count(), (
                name + " error page"
            )
            extra = await page.evaluate(
                "document.documentElement.scrollWidth-innerWidth"
            )
            assert extra <= 1, (name, extra)
            if shots:
                await page.screenshot(
                    path=shots / (name + ".png"), animations="disabled"
                )

        try:
            await visit("/latest", ".discussion-row")
            await asyncio.wait_for(tags_requested.wait(), timeout=3)
            assert not gate.is_set()
            print("PASS main content while directory pending")
            flags["slow"] = False
            gate.set()
            await page.wait_for_selector(".tag-shortcuts-bar")
            await page.wait_for_selector(
                '.home-following [data-rail-tags] a[href*="develop"]', state="attached"
            )
            await page.wait_for_selector('[data-question-id="102"] [data-lobby-count]:not(:empty)')
            await shot("home-desktop")
            # The top bar keeps both inboxes visible and gates moderation by role.
            menu = page.locator(".header-more")
            await menu.locator("summary").click()
            assert await menu.locator(".header-ranking").is_visible()
            assert await menu.locator(".account-achievements").is_visible()
            assert not await menu.locator(".account-review").count()
            assert await menu.locator(".language-select").is_visible()
            await menu.locator(".theme-btn").click()
            await page.wait_for_selector('html[data-theme="dark"]')
            await shot("home-dark")
            await menu.locator(".theme-btn").click()
            await page.wait_for_selector('html[data-theme="light"]')
            await page.keyboard.press("Escape")
            assert not await menu.locator(".theme-btn").is_visible()
            assert await menu.locator("summary").evaluate("el => document.activeElement === el")
            await page.evaluate("localStorage.removeItem('_metar_theme')")
            print("PASS preferences, keyboard return and role gating")
            assert await page.locator('[data-question-id="102"] .discussion-comment-count').get_attribute("href") == "/questions/102/a2?commentId=k3"
            await page.locator('.account-notifications').click()
            await page.wait_for_selector('.notice-row')
            await shot('notice-preview')
            assert await page.locator('.notice-row').first.get_attribute('href') == '/questions/102/a2?commentId=k3'
            await page.keyboard.press('Escape')
            await page.locator('[data-question-id="102"] [data-lobby-share]').click()
            await page.wait_for_selector('.lobby-topic a[href="/questions/102"]')
            await shot('related-chat')
            await page.locator('[data-lobby-action="all"]').click()
            print('PASS public comment and private chat projections, inbox preview')
            assert await page.locator(".discussion-row").count() == 50
            await page.locator(".discussion-row").last.scroll_into_view_if_needed()
            await page.wait_for_function(
                'document.querySelectorAll(".discussion-row").length>50'
            )
            await page.evaluate("window.scrollTo(0,0)")
            for width, height in [
                (390, 844),
                (375, 667),
                (320, 640),
                (1024, 768),
                (1440, 900),
            ]:
                await page.set_viewport_size({"width": width, "height": height})
                await page.wait_for_timeout(190)
                await shot("feed-" + str(width))
                if width == 320:
                    await menu.locator("summary").click()
                    assert await menu.locator(".header-ranking").is_visible()
                    await menu.locator(".theme-btn").click(trial=True)
                    await page.keyboard.press("Escape")
                    await page.locator(".account-notifications").click(trial=True)
                    await page.locator(".header-chat").click(trial=True)
                metric = await page.evaluate(
                    """() => {const rows=[...document.querySelectorAll('.discussion-row')], nav=document.querySelector('.mobile-bottom').getBoundingClientRect();const bottom=nav.height?nav.y:innerHeight;return [Math.round(rows[0].getBoundingClientRect().top),rows.filter(r=>r.getBoundingClientRect().bottom<=bottom).length,rows.filter(r=>r.querySelector('h3').getBoundingClientRect().bottom<=bottom).length]}"""
                )
                print("viewport, first Y, full rows, titles", width, *metric)
                if width in [375, 390]:
                    assert metric[1] >= 1 and (width != 390 or metric[2] >= 2)
            await page.locator('a.discussion-tab[href*="order=help"]').first.click()
            await page.wait_for_selector('[data-discussion-stream][data-unsolved="1"]')
            await page.locator(".discussion-row").last.scroll_into_view_if_needed()
            await page.wait_for_function(
                'document.querySelectorAll(".discussion-row").length>50'
            )
            assert any(
                v.get("page") == "6"
                and v.get("unsolved") == "1"
                and v.get("metar_kind") == "help"
                for k, v in calls
                if k == "feed"
            )
            assert "metar_kind=help" in await page.locator(
                ".discussion-toolbar > .primary"
            ).get_attribute("href")
            print("PASS help + more")
            # Submit before the lazy search bundle exists. A direct URL visit
            # should not recreate the in-memory history after clearing it.
            search = page.locator('.searchbox input[name="q"]')
            await search.fill("API")
            await search.press("Enter")
            await page.wait_for_selector(".result-row")
            assert await page.locator("[data-recent] a").all_text_contents() == ["API"]
            await page.locator('[data-action="clear-recent"]').click()
            assert not await page.locator("[data-recent]").count()
            await visit("/search?q=API", ".find-page")
            assert not await page.locator("[data-recent]").count()
            print("PASS first search, memory-only history and clear")
            await shot("search")
            for n, rows in enumerate([30, 30, 4], 1):
                if n > 1:
                    await page.get_by_role("link", name="下一页", exact=True).click()
                    await page.wait_for_selector(".find-pages [aria-current]")
                    await page.wait_for_function(
                        "page => document.querySelector('.find-pages [aria-current]')?.textContent.trim().startsWith(page+' /')",
                        arg=n,
                    )
                assert await page.locator(".result-row").count() == rows
                assert [v for k, v in calls if k == "search"][-1]["page"] == str(n)
            await page.locator(".result-row h2 a").last.click()
            await page.wait_for_selector("#native")
            await page.go_back()
            await page.wait_for_selector(".result-row")
            assert await page.locator(".result-row").count() == 4
            print("PASS 30 / 30 / 4 + native return")
            await page.locator(".find-form summary").click()
            await page.select_option(".find-form select[name=scope]", "solved")
            await page.fill(".find-form input[name=author]", "@Lin")
            await page.select_option(".find-form select[name=days]", "30")
            await page.locator(".find-tools button[type=submit]").click()
            await page.wait_for_selector(
                ".find-form select[name=scope] option[value=solved][selected]",
                state="attached",
            )
            q = [v for k, v in calls if k == "search"][-1]
            assert (q.get("scope"), q.get("author"), q.get("page"), q.get("days")) == (
                "solved",
                "Lin",
                "1",
                "30",
            )
            print("PASS advanced filters reset")
            await visit(
                "/latest?order=newest&kind=tutorial",
                '[data-discussion-stream][data-kind="tutorial"]',
            )
            assert (
                await page.locator(".discussion-row:not([data-kind=tutorial])").count()
                == 0
            )
            assert "metar_kind=tutorial" in await page.locator(
                ".discussion-toolbar > .primary"
            ).get_attribute("href")
            await page.locator('.topnav a[href="/knowledge"]').click()
            await page.wait_for_selector(".kv2")
            await page.locator('.topnav a[href="/marketplace"]').click()
            await page.wait_for_selector(".market-v2-card")
            await page.locator(".market-v2-card .market-author-link").first.click()
            await page.wait_for_selector(".ms-panel")
            await page.locator(
                '.cr-grid a[href*="/marketplace?creator="]'
            ).first.click()
            await page.wait_for_selector(".market-v2-creator")
            print("PASS feed, knowledge, market and creator round trip")
            await visit("/knowledge?view=series", "[data-kv-library] article")
            await page.locator("[data-kv-library] h3 a").first.click()
            await page.wait_for_selector(".cr-reading")
            assert (
                await page.locator(".cr-reading a").first.get_attribute("href")
                == "/questions/103"
            )
            await page.locator(".cr-reading a").first.click()
            await page.wait_for_selector("#native")
            await page.go_back()
            await page.wait_for_selector('[data-cr="forget-chapter"]')
            await page.locator('[data-cr="forget-chapter"]').click()
            await page.wait_for_selector('[data-cr="forget-chapter"]', state="detached")
            print("PASS public column library, previous chapter and clear")
            for path, sel, name in [
                ("/knowledge?q=Codex", ".kv2", "knowledge"),
                ("/latest?creator=Lin", ".cr-space", "creator"),
                ("/me?studio=profile", ".cr-space", "studio"),
                ("/me?studio=bookmarks", ".cr-space", "bookmarks"),
                ("/latest?order=following", ".cr-space", "following"),
                ("/latest?column=1", ".cr-space", "column"),
                ("/marketplace", ".market-grid", "market"),
                ("/search?q=API", ".find-page", "search"),
            ]:
                print("surface", name)
                await visit(path, sel)
                if name in ["studio", "creator"]:
                    await page.wait_for_selector("[data-share-creator]")
                    if name == "creator":
                        await page.wait_for_selector(
                            '.sp-link[href="/marketplace/item/9"]'
                        )
                    assert await page.locator(".ms-panel li").count() == (
                        6 if name == "studio" else 5
                    )
                if name == "market":
                    assert await page.locator(".market-v2-card").count() == 3
                await shot(name + "-wide")
                await page.set_viewport_size({"width": 375, "height": 667})
                await shot(name + "-narrow")
                await page.set_viewport_size({"width": 1440, "height": 900})
            await visit('/latest?chatPost=102', '.lobby-topic a[href="/questions/102"]')
            assert await page.locator('.lobby-message').count() == 3
            flags["member"] = False
            await visit("/latest?order=following", ".prod-login-card")
            await page.set_viewport_size({"width": 390, "height": 844})
            await page.evaluate(
                """()=>{localStorage.setItem('metar-language','en_US');}"""
            )
            await page.emulate_media(color_scheme="dark")
            await visit("/latest", ".community-discussions")
            await shot("guest-en")
            await menu.locator("summary").click()
            assert await menu.locator(".language-select").is_visible()
            assert not await menu.locator(".header-ranking, .account-achievements, .account-review").count()
            assert not await page.locator(".header-chat, .account-notifications").count()
            await page.keyboard.press("Escape")
            assert (
                await page.locator(".topbar")
                .get_by_text("Discover", exact=True)
                .count()
                > 0
            )
            print("PASS signed-out and English")
            assert not errors, errors
            print("PASS no runtime errors")
        except Exception as e:
            print(
                "FAILED",
                type(e).__name__,
                "route",
                u.urlsplit(page.url).path,
                "runtime",
                errors,
            )
            if shots:
                await page.screenshot(path=shots / "failing.png")
            raise
        finally:
            gate.set()
            await browser.close()


if __name__ == "__main__":
    ap = argparse.ArgumentParser()
    ap.add_argument("build", type=P)
    ap.add_argument("shots", nargs="?", type=P)
    args = ap.parse_args()
    asyncio.run(run(args.build.resolve(), args.shots))
