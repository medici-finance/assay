### Changed
- Desk commands that wait for the same lock, such as the audit lock, no longer wake at the same moment. One got the lock then and the others slept on, for up to half a second, while it was free again. With 20 waiters that started together and held the lock for 30 ms each, the last one is done after about 1 second in place of 7.7.
