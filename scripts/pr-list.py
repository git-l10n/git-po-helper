"""List all open pull requests in GitHub API order."""

import argparse
import sys

from pr_tools.common import Error, api, repository


def rows(repo, quiet):
    page = 1
    while True:
        pulls = api(repo, f"pulls?state=open&per_page=100&page={page}")
        if not isinstance(pulls, list):
            raise Error(f"{repo} list page {page}: invalid response")
        for pull in pulls:
            if (
                not isinstance(pull, dict)
                or type(pull.get("number")) is not int
                or pull["number"] <= 0
                or not isinstance(pull.get("title"), str)
            ):
                raise Error(f"{repo} list page {page}: invalid pull request")
            title = pull["title"].replace("\r", " ").replace("\n", " ")
            yield str(pull["number"]) if quiet else f"{pull['number']}\t{title}"
        if len(pulls) < 100:
            return
        page += 1


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("-q", action="store_true", help="print only PR numbers")
    args = parser.parse_args()
    try:
        # A failed later page must not feed partial results to a pipeline.
        output = "".join(row + "\n" for row in rows(repository(), args.q))
        sys.stdout.write(output)
    except Error as exc:
        print(exc, file=sys.stderr)
        return 1
    except KeyboardInterrupt:
        return 130
    return 0


if __name__ == "__main__":
    sys.exit(main())
