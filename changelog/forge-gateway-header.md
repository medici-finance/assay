### Added
- The desk tools work with a GitLab behind a gateway that asks for a header. They send the `http.https://<host>/.extraHeader` of your global Git configuration to that host, as Git does. A header that says who is asking, such as `Authorization`, is still ignored.
