#!/usr/bin/env python3
"""Fix app.js translation usage - convert t:"key" to "t:key" for h() function."""

with open('src/server/web/static/app.js', 'r', encoding='utf-8') as f:
    content = f.read()

# Fix the pattern: t:"key" -> "t:key" (for h() function)
import re

# Pattern: t:"key" where it's used as a string argument to h()
# The h() function expects "t:key" format
content = re.sub(r't:"([^"]+)"', r'"t:\1"', content)

# Also fix any remaining instances
content = re.sub(r"t:'([^']+)'", r'"t:\1"', content)

with open('src/server/web/static/app.js', 'w', encoding='utf-8') as f:
    f.write(content)

print("Fixed translation key format in app.js")